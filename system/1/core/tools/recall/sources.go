// this is kind of dumb but maybe helpful. runs bm25 on episodes' converstations to find relevant context for backwards refs
// could be highly inefficient and not worth it. dont know
package recall

import (
	"context"
	"errors"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"mem/system/2/core/conversation"
	"mem/system/2/core/episode"
)

type Source struct {
	SourceTurn
	Before []SourceTurn `json:"before,omitempty"`
	After  []SourceTurn `json:"after,omitempty"`
}

type SourceTurn struct {
	MessageID  string     `json:"message_id"`
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	RecordedAt *time.Time `json:"recorded_at,omitempty"`
}

type SourceSearch struct {
	Episodes      episode.Reader
	Conversations conversation.Reader
}

type sourceMatch struct {
	note       episode.Episode
	excerpt    Source
	score      float64
	introduces bool
}

var wordPattern = regexp.MustCompile(`[\pL\pN]+`)

type document struct {
	terms  map[string]int
	length int
}

func tokenize(text string, queryTerms map[string]int) document {
	words := wordPattern.FindAllString(strings.ToLower(text), -1)
	d := document{terms: make(map[string]int), length: len(words)}
	for _, w := range words {
		if queryTerms == nil || queryTerms[w] != 0 {
			d.terms[w]++
		}
	}
	return d
}

func speech(item map[string]any) (string, string) {
	role, _ := item["role"].(string)
	if role != "user" && role != "assistant" {
		return "", ""
	}
	if kind, _ := item["type"].(string); kind != "" && kind != "message" {
		return "", ""
	}
	switch content := item["content"].(type) {
	case string:
		return role, content
	case []any:
		var parts []string
		for _, raw := range content {
			block, _ := raw.(map[string]any)
			switch block["type"] {
			case "text", "input_text", "output_text":
				if text, ok := block["text"].(string); ok {
					parts = append(parts, text)
				}
			}
		}
		return role, strings.Join(parts, "\n")
	}
	return "", ""
}

func (s SourceSearch) find(ctx context.Context, query string) ([]sourceMatch, error) {
	terms := tokenize(query, nil).terms
	if len(terms) == 0 {
		return nil, nil
	}
	notes, err := s.Episodes.Read(ctx, episode.Query{})
	if err != nil {
		return nil, err
	}
	anchors := make(map[string]map[string][]episode.Episode)
	for _, e := range notes.Episodes {
		if e.ConversationID == "" || e.CapturedAfter == "" {
			continue
		}
		if anchors[e.ConversationID] == nil {
			anchors[e.ConversationID] = make(map[string][]episode.Episode)
		}
		anchors[e.ConversationID][e.CapturedAfter] = append(anchors[e.ConversationID][e.CapturedAfter], e)
	}
	type turn struct {
		source SourceTurn
		doc    document
	}
	type window struct {
		turns []turn
		notes []episode.Episode
	}
	var windows []window
	df := make(map[string]int)
	var count, length int
	for id, byItem := range anchors {
		transcript, err := s.Conversations.ReadContext(ctx, conversation.Query{ConversationID: id})
		if errors.Is(err, conversation.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var turns []turn
		for _, m := range transcript.Messages {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			role, text := speech(m.Item)
			if text != "" {
				d := tokenize(text, terms)
				count++
				length += d.length
				for w := range terms {
					if d.terms[w] > 0 {
						df[w]++
					}
				}
				turns = append(turns, turn{SourceTurn{m.ID, role, text, m.RecordedAt}, d})
			}
			if captured := byItem[m.ID]; len(captured) != 0 {
				if len(turns) > 0 {
					windows = append(windows, window{turns, captured})
				}
				turns = nil
			}
		}
	}
	if length == 0 {
		return nil, nil
	}
	avg := float64(length) / float64(count)
	idf := make(map[string]float64)
	var strongestWord float64
	for w, n := range df {
		idf[w] = max(0, math.Log((float64(count-n)+0.5)/(float64(n)+0.5)))
		strongestWord = max(strongestWord, idf[w])
	}
	words := make([]string, 0, len(idf))
	for w := range idf {
		words = append(words, w)
	}
	sort.Strings(words)
	score := func(d document, averageLength float64) float64 {
		const k1, b = 1.2, 0.75
		var sum float64
		for _, w := range words {
			f := float64(d.terms[w])
			sum += idf[w] * f * (k1 + 1) / (f + k1*(1-b+b*float64(d.length)/averageLength))
		}
		return sum
	}
	var matches []sourceMatch
	if len(windows) == 0 {
		return matches, nil
	}
	var windowLength int
	for _, span := range windows {
		for _, t := range span.turns {
			windowLength += t.doc.length
		}
	}
	if windowLength == 0 {
		return matches, nil
	}
	avgWindow := float64(windowLength) / float64(len(windows))
	for _, span := range windows {
		var best float64
		var index int
		passage := document{terms: make(map[string]int)}
		for i, t := range span.turns {
			passage.length += t.doc.length
			for w, n := range t.doc.terms {
				passage.terms[w] += n
			}
			if v := score(t.doc, avg); v > best {
				best, index = v, i
			}
		}
		if best == 0 {
			continue
		}
		pick := span.notes[0]
		noteScore := score(tokenize(pick.Content, terms), avg)
		for _, e := range span.notes[1:] {
			v := score(tokenize(e.Content, terms), avg)
			if v > noteScore || (v == noteScore && e.ID < pick.ID) {
				pick, noteScore = e, v
			}
		}
		relevance := max(best, score(passage, avgWindow))
		strong := relevance >= strongestWord
		excerpt := Source{SourceTurn: span.turns[index].source}
		if strong {
			for _, t := range span.turns[:index] {
				excerpt.Before = append(excerpt.Before, t.source)
			}
			for _, t := range span.turns[index+1:] {
				excerpt.After = append(excerpt.After, t.source)
			}
		}
		matches = append(matches, sourceMatch{note: pick, excerpt: excerpt, score: relevance, introduces: strong || best > noteScore})

	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].note.ID < matches[j].note.ID
	})
	return matches, nil
}

func mergeSources(hits []Result, sources []sourceMatch) []Result {
	if len(sources) == 0 {
		return hits
	}
	positions := make(map[string]int, len(hits))
	for i := range hits {
		hits[i].score = 1 / float64(i+1)
		if hits[i].Type == "episode" {
			positions[hits[i].ID] = i
		}
	}
	sourceRank := 0
	for _, match := range sources {
		e := match.note
		i, ok := positions[e.ID]
		if !ok && !match.introduces {
			continue
		}
		sourceRank++
		if !ok {
			i = len(hits)
			hits = append(hits, Result{Type: "episode", ID: e.ID, ContributorID: e.ContributorID, Content: e.Content, RecordedAt: &e.RecordedAt,
				ConversationID: e.ConversationID, CapturedAfter: e.CapturedAfter, Match: Evidence{MatchedTerms: []string{}}})
			positions[e.ID] = i
		}
		r := &hits[i]
		r.score += 1 / float64(sourceRank)
		r.Match.MatchedBy = append(r.Match.MatchedBy, "source")
		r.Match.SourceScore = &match.score
		r.Source = &match.excerpt
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	return hits
}

func fitSourceContext(hits []Result, limit int) {
	room := max(0, limit-len(hits))
	for i := range hits {
		s := hits[i].Source
		if s == nil {
			continue
		}
		n := len(s.Before) + len(s.After)
		if n > room {
			s.Before = nil
			s.After = nil
			continue
		}
		room -= n
	}
}
