package wiki

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const personContent = "# Person\n\nA person connected to [[other|Other]].[^p]\n\n## Preferences\n\nPrefers morning exercise.[^p]\n\n### More detail\n\nSleep improved.\n\n## References\n\n[^p]: episode:e1\n"

func TestParseWikiStructure(t *testing.T) {
	page, err := Parse("person", personContent+"\n## Backlinks\n\n- [[stale]]\n")
	if err != nil {
		t.Fatal(err)
	}
	if page.ID != "person" || page.Title != "Person" || len(page.Sections) != 2 || page.Sections[0].ID != "person:(Top)" || page.Sections[1].ID != "person:Preferences" {
		t.Fatalf("wrong parsed sections: %+v", page)
	}
	if strings.Contains(page.Content, "Backlinks") || strings.Contains(page.Sections[1].Text, "episode:e1") || !strings.Contains(page.Sections[1].Text, "### More detail") {
		t.Fatalf("metadata/nested sections mishandled: %+v", page)
	}
	if len(page.EpisodeIDs) != 1 || page.EpisodeIDs[0] != "e1" || len(page.Links) != 1 || page.Links[0].WikiID != "other" {
		t.Fatalf("wrong citations or links: %+v", page)
	}
	same, err := Parse("person", personContent)
	if err != nil {
		t.Fatal(err)
	}
	if same.Fingerprint != page.Fingerprint {
		t.Fatal("derived backlinks changed authored-content fingerprint")
	}
	changed, err := Parse("person", strings.Replace(personContent, "Sleep improved.", "Sleep improved further.", 1))
	if err != nil {
		t.Fatal(err)
	}
	if changed.Sections[0].Fingerprint != page.Sections[0].Fingerprint || changed.Sections[1].Fingerprint == page.Sections[1].Fingerprint {
		t.Fatal("section fingerprints did not isolate the change")
	}
	// Markdown code/comments are content, but their illustrative links and refs are not evidence or graph edges.
	code := "# Examples\n\nA grounded lead.[^p]\n\n```md\n## Not a section\n[[bad/target]] [^missing]\n```\n\n`[[also/bad]] [^missing]`\n\n<!-- [[hidden/bad]] [^missing] -->\n\n[^p]: episode:e1\n"
	examples, err := Parse("examples", code)
	if err != nil {
		t.Fatal(err)
	}
	if len(examples.Sections) != 1 || len(examples.Links) != 0 || len(examples.EpisodeIDs) != 1 || strings.Contains(examples.Sections[0].Text, "episode:e1") {
		t.Fatalf("code/comment created false structure: %+v", examples)
	}
	for name, content := range map[string]string{
		"missing lead":               "# Empty\n\n## Detail\n\nText.\n",
		"only reference definitions": "# Empty\n\n[^p]: episode:e1\n",
		"duplicate sections":         "# Page\n\nLead.\n\n## Same\n\nA\n\n## same\n\nB\n",
		"reserved lead label":        "# Page\n\nLead.\n\n## (Top)\n\nText.\n",
		"multiple titles":            "# Page\n\nLead.\n\n# Another\n\nText.\n",
		"missing citation":           "# Page\n\nLead.[^missing]\n",
		"duplicate citation":         "# Page\n\nLead.[^p]\n\n[^p]: episode:e1\n[^p]: episode:e2\n",
		"invalid link":               "# Page\n\nLead [[../outside]].\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse("page", content); err == nil {
				t.Fatal("invalid wiki accepted")
			}
		})
	}
	if _, err := Parse("../outside", personContent); err == nil {
		t.Fatal("unsafe wiki ID accepted")
	}
}

func TestSaveRequiresLabeledReferences(t *testing.T) {
	valid := "# Person\n\nA grounded lead.[^p]\n\n## References\n\n[^p]: episode:e1\n"
	bare := strings.Replace(valid, "## References\n\n", "", 1)
	for name, content := range map[string]string{
		"lead only with references":       valid,
		"optional content section":        strings.Replace(valid, "## References", "## Detail\n\nUseful distinct detail.[^p]\n\n## References", 1),
		"illustrative definition in code": strings.Replace(valid, "## References", "```markdown\n[^example]: episode:illustration\n```\n\n## References", 1),
	} {
		t.Run(name, func(t *testing.T) {
			page, err := ParseForSave("person", content)
			if err != nil {
				t.Fatal(err)
			}
			for _, section := range page.Sections {
				if strings.EqualFold(section.Label, "References") {
					t.Fatal("reference metadata became an indexed content section")
				}
			}
		})
	}
	for name, content := range map[string]string{
		"bare definitions":                      bare,
		"heading in code only":                  strings.Replace(bare, "[^p]:", "```markdown\n## References\n```\n\n[^p]:", 1),
		"definition before references":          bare + "\n## References\n",
		"definitions scattered across sections": strings.Replace(valid, "## References", "[^other]: episode:e2\n\n## References", 1),
		"references before content section":     valid + "\n## Detail\n\nUseful detail.\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseForSave("person", content); err == nil || !strings.Contains(err.Error(), "References") {
				t.Fatalf("expected actionable reference-format error, got %v", err)
			}
			store := &FileStore{Directory: t.TempDir()}
			if _, err := store.Save(context.Background(), Change{ID: "person", Content: content}); err == nil {
				t.Fatal("storage accepted invalid reference structure")
			}
		})
	}
	// Tightening writes must not make previously saved evidence unreadable.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "person.wiki"), []byte("---\nid: person\n---\n\n"+bare), 0600); err != nil {
		t.Fatal(err)
	}
	pages, err := (&FileStore{Directory: dir}).Get(context.Background(), []string{"person"})
	if err != nil || len(pages.Wikis) != 1 || pages.Wikis[0].Content != bare {
		t.Fatalf("legacy page is no longer readable: %+v %v", pages, err)
	}
}

func TestFileStoreLifecycleLinksSearchAndConflicts(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store := &FileStore{Directory: dir}
	first, err := store.Save(ctx, Change{ID: "person", Content: personContent})
	if err != nil {
		t.Fatal(err)
	}
	if !first.Created || !first.Changed || len(first.ChangedSections) != 2 || first.Wiki.Links[0].Exists {
		t.Fatalf("wrong creation: %+v", first)
	}
	// An unrelated filename must not become the identity of a page.
	if err := os.Rename(filepath.Join(dir, "person.wiki"), filepath.Join(dir, "different-name.wiki")); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(ctx, []string{"person", "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Wikis) != 1 || len(got.MissingIDs) != 1 {
		t.Fatalf("ID lookup depends on filename: %+v", got)
	}
	if _, err := store.Save(ctx, Change{ID: "person", Content: personContent}); !errors.Is(err, ErrConflict) {
		t.Fatalf("creation overwrote an existing page: %v", err)
	}
	if _, err := store.Save(ctx, Change{ID: "different-name", Content: "# Collision\n\nLead.\n\n## References\n"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("filename collision overwrote another ID: %v", err)
	}
	otherContent := "# Other\n\nConnected to [[person|Person]].[^p]\n\n## References\n\n[^p]: episode:e1\n"
	if _, err := store.Save(ctx, Change{ID: "other", Content: otherContent}); err != nil {
		t.Fatal(err)
	}
	got, err = store.Get(ctx, []string{"person"})
	if err != nil {
		t.Fatal(err)
	}
	person := got.Wikis[0]
	if !person.Links[0].Exists || len(person.Backlinks) != 1 || person.Backlinks[0].WikiID != "other" || person.Fingerprint != first.Wiki.Fingerprint {
		t.Fatalf("backlinks rewrote the target page: %+v", person)
	}
	before, err := os.Stat(filepath.Join(dir, "different-name.wiki"))
	if err != nil {
		t.Fatal(err)
	}
	noChange, err := store.Save(ctx, Change{ID: "person", Content: personContent, ExpectedFingerprint: person.Fingerprint})
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(filepath.Join(dir, "different-name.wiki"))
	if err != nil {
		t.Fatal(err)
	}
	if noChange.Changed || !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("no-op save rewrote the page")
	}
	// Reference definitions and generated backlinks must not produce search matches.
	for _, query := range []string{"episode:e1", "References"} {
		result, err := store.Search(ctx, SearchQuery{Keywords: []string{query}})
		if err != nil {
			t.Fatal(err)
		}
		if result.TotalMatching != 0 {
			t.Fatalf("metadata leaked into search: %s %+v", query, result)
		}
	}
	result, err := store.Search(ctx, SearchQuery{Keywords: []string{"morning exercise"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Method != "keyword" || len(result.Matches) != 1 || result.Matches[0].Wiki.ID != "person" || result.Matches[0].Sections[0].ID != "person:Preferences" || !strings.Contains(result.Matches[0].Wiki.Content, "## References") {
		t.Fatalf("search did not return section matches plus whole wiki: %+v", result)
	}
	// Terms split across unrelated sections do not constitute a section match.
	result, err = store.Search(ctx, SearchQuery{Keywords: []string{"connected morning"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalMatching != 0 {
		t.Fatal("search matched a whole-page concatenation rather than sections")
	}
	result, err = store.Search(ctx, SearchQuery{Keywords: []string{"connected"}, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalMatching != 2 || !result.HasMore || result.NextOffset == nil || *result.NextOffset != 1 {
		t.Fatalf("search hid coverage: %+v", result)
	}
	updatedContent := strings.Replace(personContent, "## Preferences", "## Routine", 1)
	updated, err := store.Save(ctx, Change{ID: "person", Content: updatedContent, ExpectedFingerprint: person.Fingerprint})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Created || len(updated.ChangedSections) != 1 || updated.ChangedSections[0] != "person:Routine" || len(updated.RemovedSections) != 1 || updated.RemovedSections[0] != "person:Preferences" {
		t.Fatalf("section rename was not tracked: %+v", updated)
	}
	if _, err := store.Save(ctx, Change{ID: "person", Content: personContent, ExpectedFingerprint: person.Fingerprint}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale save succeeded: %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := store.Get(canceled, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation ignored: %v", err)
	}
}

func TestIndependentFileStoresCannotBothCommitTheSameVersion(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	first := &FileStore{Directory: dir}
	second := &FileStore{Directory: dir}
	original, err := first.Save(ctx, Change{ID: "person", Content: personContent})
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	outcomes := make(chan error, 2)
	var workers sync.WaitGroup
	for i, store := range []*FileStore{first, second} {
		workers.Add(1)
		go func(i int, store *FileStore) {
			defer workers.Done()
			<-start
			content := strings.Replace(personContent, "Sleep improved.", []string{"Sleep improved a little.", "Sleep improved a lot."}[i], 1)
			_, err := store.Save(ctx, Change{ID: "person", Content: content, ExpectedFingerprint: original.Wiki.Fingerprint})
			outcomes <- err
		}(i, store)
	}
	close(start)
	workers.Wait()
	close(outcomes)
	success, conflict := 0, 0
	for err := range outcomes {
		if err == nil {
			success++
		} else if errors.Is(err, ErrConflict) {
			conflict++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("version comparison was not serialized across stores: success=%d conflict=%d", success, conflict)
	}
	// A waiting lock honors the caller's deadline.
	release, err := first.lock(ctx, ".lock", true)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	deadline, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	if _, err := second.Get(deadline, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("blocked read ignored deadline: %v", err)
	}
}

func TestCanonicalEpisodeReferencesOnlyRewritesDefinitionTargets(t *testing.T) {
	content := "# Page\n\nThe text episode:7d5e63d5 remains literal.[^source][^other]\n\n```markdown\n[^example]: episode:7d5e63d5\n```\n\n<!-- [^hidden]: episode:7d5e63d5 -->\n\n## References\n\n[^source]: episode:7d5e63d5 source note\n[^other]: episode:406646ed\n"
	resolved := map[string]string{
		"7d5e63d5": "7d5e63d55779527c68c3261b3bcd13b5",
		"406646ed": "406646ed5df97a5caf6c45e4ecb97a51",
	}
	want := strings.Replace(content, "[^source]: episode:7d5e63d5", "[^source]: episode:"+resolved["7d5e63d5"], 1)
	want = strings.Replace(want, "[^other]: episode:406646ed", "[^other]: episode:"+resolved["406646ed"], 1)
	got := CanonicalEpisodeReferences(content, resolved)
	if got != want {
		t.Fatalf("rewrote authored material outside real reference targets:\n%s", got)
	}
	if _, err := ParseForSave("page", got); err != nil {
		t.Fatal(err)
	}
}
