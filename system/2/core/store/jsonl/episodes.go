package jsonl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mem/system/2/core/episode"
)

type Episodes struct {
	Directory string
	Pending   *Pending
}

func (s *Episodes) path() string { return filepath.Join(s.Directory, "episodes.jsonl") }

func prefix(id string) string { return id[:min(len(id), episode.PrefixLength)] }

// read episodes from the jsonl store and perform key word search with applied filters
func (s *Episodes) Read(ctx context.Context, q episode.Query) (episode.Result, error) {
	if err := q.Validate(); err != nil {
		return episode.Result{}, err
	}
	if strings.TrimSpace(s.Directory) == "" {
		return episode.Result{}, errors.New("episode file is not configured")
	}
	records, incomplete, err := readFile[episode.Episode](ctx, s.path())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return episode.Result{}, fmt.Errorf("read episodes: %w", err)
	}
	seen := make(map[string]bool, len(records))

	// count how many times a id prefix appears in retrieved episodes
	prefixCounts := make(map[string]int, len(records))
	for _, record := range records {
		if err := ctx.Err(); err != nil {
			return episode.Result{}, err
		}
		if record.ID == "" || strings.TrimSpace(record.Content) == "" || record.RecordedAt.IsZero() {
			return episode.Result{}, errors.New("episode is missing id, content, or recorded_at")
		}
		if seen[record.ID] {
			return episode.Result{}, fmt.Errorf("duplicate episode ID: %s", record.ID)
		}
		seen[record.ID] = true
		prefixCounts[prefix(record.ID)]++
	}
	resolved, missing, err := episode.ResolveIDs(q.IDs, records)
	if err != nil {
		return episode.Result{}, err
	}
	wanted := make(map[string]bool, len(resolved))
	for _, id := range resolved {
		wanted[id] = true
	}
	matches := make([]episode.Episode, 0)

	// split query into words
	words := strings.Fields(strings.ToLower(q.Query))
	phrase := strings.ToLower(q.Phrase)
	for _, record := range records {
		if err := ctx.Err(); err != nil {
			return episode.Result{}, err
		}
		if len(q.IDs) > 0 && !wanted[record.ID] {
			continue
		}
		if q.ConversationID != "" && record.ConversationID != q.ConversationID {
			continue
		}
		if q.Since != nil && record.RecordedAt.Before(*q.Since) {
			continue
		}
		if q.Until != nil && record.RecordedAt.After(*q.Until) {
			continue
		}
		content := strings.ToLower(record.Content)
		if !strings.Contains(content, phrase) {
			continue
		}
		matched := true
		for _, word := range words {
			if !strings.Contains(content, word) {
				matched = false
				break
			}
		}
		if matched {
			record.Citation = episode.Citation(record.ID, prefixCounts[prefix(record.ID)] > 1)
			matches = append(matches, record)
		}
	}
	if q.NewestFirst {
		// Break ties by reverse source order, as in Postgres.
		slices.Reverse(matches)
		slices.SortStableFunc(matches, func(a, b episode.Episode) int {
			return b.RecordedAt.Compare(a.RecordedAt)
		})
	}
	result := episode.Result{TotalMatching: len(matches), IncompleteTail: incomplete}
	if len(missing) > 0 {
		result.MissingIDs = missing
	}
	start := min(q.Offset, len(matches))
	count := len(matches) - start
	if q.Limit > 0 {
		count = min(count, q.Limit)
	}
	end := start + count
	result.Episodes = matches[start:end]
	result.HasMore = end < len(matches)
	if result.HasMore {
		result.NextOffset = &end
	}
	return result, nil
}

func (s *Episodes) Save(ctx context.Context, e episode.Episode) error {
	if err := s.append(ctx, e); err != nil {
		return err
	}
	if s.Pending == nil {
		return errors.New("pending store is required")
	}
	if err := s.Pending.Enqueue(ctx, e.ID); err != nil {
		return fmt.Errorf("episode %s stored; enqueue pending work: %w", e.ID, err)
	}
	return nil
}

func (s *Episodes) append(ctx context.Context, e episode.Episode) error {
	if e.ID == "" || strings.TrimSpace(e.Content) == "" || e.RecordedAt.IsZero() {
		return errors.New("episode ID, content, and recording time are required")
	}
	e.Citation = ""
	unlock, err := lock(ctx, s.Directory, ".episodes.lock", true)
	if err != nil {
		return err
	}
	defer unlock()
	data, err := os.ReadFile(s.path())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	validEnd := int64(0)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var previous episode.Episode
		err := decoder.Decode(&previous)
		if errors.Is(err, io.EOF) {
			validEnd = int64(len(data))
			break
		}
		if errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read episode log: %w", err)
		}
		validEnd = decoder.InputOffset()
		if previous.ID == e.ID {
			if previous.Content != e.Content || !previous.RecordedAt.Equal(e.RecordedAt) {
				return errors.New("episode ID already has different content or recording time")
			}
			return nil
		}
	}
	encoded, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("encode episode: %w", err)
	}
	encoded = append(encoded, '\n')
	if validEnd > 0 && data[validEnd-1] != '\n' {
		encoded = append([]byte{'\n'}, encoded...)
	}
	file, err := os.OpenFile(s.path(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return fmt.Errorf("open episode log: %w", err)
	}
	defer file.Close()
	if validEnd < int64(len(data)) {
		if err := file.Truncate(validEnd); err != nil {
			return err
		}
	}
	if n, err := file.Write(encoded); err != nil {
		return fmt.Errorf("append episode: %w", err)
	} else if n != len(encoded) {
		return fmt.Errorf("append episode: %w", io.ErrShortWrite)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync episode log: %w", err)
	}
	return file.Close()
}

func (s *Episodes) LinkConversation(ctx context.Context, id, conversationID, capturedAfter string) error {
	unlock, err := lock(ctx, s.Directory, ".episodes.lock", true)
	if err != nil {
		return err
	}
	defer unlock()
	data, err := os.ReadFile(s.path())
	if err != nil {
		return err
	}
	var output bytes.Buffer
	found := false
	for _, line := range bytes.Split(data, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var e episode.Episode
		if err := json.Unmarshal(line, &e); err != nil {
			return err
		}
		if e.ID == id {
			if e.ConversationID != "" {
				if e.ConversationID != conversationID {
					return errors.New("episode already belongs to another conversation")
				}
				return nil // A repeated hook must not move the original capture point.
			}
			e.ConversationID = conversationID
			e.CapturedAfter = capturedAfter
			found = true
		}
		encoded, err := json.Marshal(e)
		if err != nil {
			return err
		}
		output.Write(encoded)
		output.WriteByte('\n')
	}
	if !found {
		return errors.New("episode not found")
	}
	return writeAtomic(ctx, s.path(), output.Bytes())
}
