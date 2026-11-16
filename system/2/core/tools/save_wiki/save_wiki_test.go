package savewiki

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mem/system/2/core/episode"
	"mem/system/2/core/wiki"
)

type evidenceReader func(context.Context, episode.Query) (episode.Result, error)

func (f evidenceReader) Read(ctx context.Context, q episode.Query) (episode.Result, error) {
	return f(ctx, q)
}

func TestSaveChecksBackendVersionWithoutModelToken(t *testing.T) {
	ctx := context.Background()
	store := &wiki.FileStore{Directory: t.TempDir()}
	content := "# Page\n\nAn established observation.[^source]\n\n## References\n\n[^source]: episode:e1\n"
	original, err := store.Save(ctx, wiki.Change{ID: "page", Content: content})
	if err != nil {
		t.Fatal(err)
	}
	competing := strings.Replace(content, "established observation", "newer observation", 1)
	// Another writer changes the wiki after this save reads its current version,
	// while evidence validation is taking place.
	tool := Tool{Wikis: store, Episodes: evidenceReader(func(context.Context, episode.Query) (episode.Result, error) {
		_, err := store.Save(ctx, wiki.Change{ID: "page", Content: competing, ExpectedFingerprint: original.Wiki.Fingerprint})
		return episode.Result{Episodes: []episode.Episode{{ID: "e1"}}}, err
	})}
	draft := strings.Replace(content, "established observation", "draft observation", 1)
	if _, err := tool.Execute(ctx, Input{ID: "page", Content: draft}); !errors.Is(err, wiki.ErrConflict) {
		t.Fatalf("in-flight change was overwritten: %v", err)
	}
	current, err := store.Get(ctx, []string{"page"})
	if err != nil {
		t.Fatal(err)
	}
	if current.Wikis[0].Content != competing {
		t.Fatal("failed save changed the competing page")
	}
	tool.Episodes = evidenceReader(func(context.Context, episode.Query) (episode.Result, error) {
		return episode.Result{Episodes: []episode.Episode{{ID: "e1"}}}, nil
	})
	changed, err := tool.Execute(ctx, Input{ID: "page", Content: draft})
	if err != nil {
		t.Fatal(err)
	}
	if changed.Created || !changed.Changed {
		t.Fatalf("ID/content update did not succeed: %+v", changed)
	}
	unchanged, err := tool.Execute(ctx, Input{ID: "page", Content: draft})
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Changed {
		t.Fatal("identical content was rewritten")
	}
}

func TestSaveResolvesCitationsWithoutWeakeningEvidenceChecks(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "episodes.jsonl")
	reader := &episode.JSONLStore{Path: path}
	store := &wiki.FileStore{Directory: filepath.Join(dir, "wikis")}
	tool := Tool{Wikis: store, Episodes: reader}
	id := "7d5e63d55779527c68c3261b3bcd13b5"
	record := episode.Episode{ID: id, Content: "Considering Apple.", RecordedAt: time.Now().UTC()}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	read, err := reader.Read(ctx, episode.Query{Query: "Apple"})
	if err != nil {
		t.Fatal(err)
	}
	content := "# Investing\n\nConsidering Apple.[^source]\n\n## References\n\n[^source]: " + read.Episodes[0].Citation + "\n"
	saved, err := tool.Execute(ctx, Input{ID: "investing", Content: content})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Wiki.EpisodeIDs) != 1 || saved.Wiki.EpisodeIDs[0] != id || !strings.Contains(saved.Wiki.Content, "[^source]: episode:"+id) {
		t.Fatalf("abbreviation leaked into persisted evidence identity: %+v", saved)
	}
	wikiPath := filepath.Join(dir, "wikis", "investing.wiki")
	before, err := os.ReadFile(wikiPath)
	if err != nil {
		t.Fatal(err)
	}
	// A malformed long ID is not repaired by guessing from a shared prefix.
	wrong := strings.Replace(content, read.Episodes[0].Citation, "episode:7d5e63d55797a5caf6c45e4ecb97b5", 1)
	if _, err := tool.Execute(ctx, Input{ID: "investing", Content: wrong}); err == nil || !strings.Contains(err.Error(), "No wiki was saved") || !strings.Contains(err.Error(), "read_episodes") {
		t.Fatalf("invalid reference lacked a recovery path: %v", err)
	}
	// A collision introduced after retrieval invalidates the short draft, but
	// never rebinds its reference or changes the already saved full-ID evidence.
	collision := episode.Episode{ID: "7d5e63d5000000000000000000000000", Content: "Another experience.", RecordedAt: time.Now().UTC()}
	collisionData, err := json.Marshal(collision)
	if err != nil {
		t.Fatal(err)
	}
	data = append(append(data, '\n'), append(collisionData, '\n')...)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := tool.Execute(ctx, Input{ID: "investing", Content: content}); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("newly ambiguous reference was accepted: %v", err)
	}
	after, err := os.ReadFile(wikiPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed reference validation changed the wiki")
	}
	retrieved, err := reader.Read(ctx, episode.Query{Query: "Apple"})
	if err != nil {
		t.Fatal(err)
	}
	recovered := strings.Replace(content, read.Episodes[0].Citation, retrieved.Episodes[0].Citation, 1)
	unchanged, err := tool.Execute(ctx, Input{ID: "investing", Content: recovered})
	if err != nil || unchanged.Changed {
		t.Fatalf("retrieval did not recover a valid no-op save: %+v %v", unchanged, err)
	}
}
