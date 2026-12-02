package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"mem/system/1/core/conversation"
	recalltool "mem/system/1/core/tools/recall"
	episode "mem/system/1/core/tools/remember_episode"
	archive "mem/system/2/core/episode"
	getconversation "mem/system/2/core/tools/get_conversation_context"
	getwiki "mem/system/2/core/tools/get_wiki"
	"mem/system/2/core/wiki"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestSystem1RecallOverHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	const query = "Which exercise helps you rest?"
	requests := make(chan []string, 10)
	embeddings := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil ||
			r.URL.Path != "/embeddings" || input.Model != "test-model" {
			http.Error(w, "invalid embedding request", http.StatusBadRequest)
			return
		}
		requests <- input.Input
		type vector struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		var data []vector
		for i, text := range input.Input {
			embedding := []float32{0, 3, 0}
			switch {
			case text == "morning exercise" || text == "watercolor at dawn" || strings.Contains(text, "lake sunrise"):
				embedding = []float32{0, 0, 1}
			case text == strings.ToLower(query) || strings.Contains(text, "improved sleep"):
				embedding = []float32{2, 0, 0}
			case strings.Contains(text, "drift off"):
				embedding = []float32{1, 3, 0}
			}
			data = append(data, vector{Index: i, Embedding: embedding})
		}
		slices.Reverse(data)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer embeddings.Close()
	t.Setenv("OPENAI_BASE_URL", embeddings.URL)
	t.Setenv("MEM_EMBEDDING_MODEL", "test-model")
	t.Setenv("OPENAI_API_KEY", "")
	wikis := &wiki.FileStore{Directory: filepath.Join(dir, "wikis"), Embeddings: wiki.OpenAIEmbeddingsFromEnv()}
	writer := &wiki.FileStore{Directory: wikis.Directory}
	episodes := &episode.JSONLEpisodeStore{Directory: filepath.Join(dir, "episodes")}
	conversations := &conversation.JSONLStore{Directory: filepath.Join(dir, "conversations")}
	server := httptest.NewServer(newHTTPHandler(episodes, conversations, failingEnqueuer{}, wikis, false))
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "recall-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		for _, schema := range []any{tool.InputSchema, tool.OutputSchema} {
			data, err := json.Marshal(schema)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte(`"type":[`)) {
				t.Errorf("%s published an array-valued type: %s", tool.Name, data)
			}
		}
	}

	if err := episodes.Save(ctx, episode.Episode{ID: "e1", Content: "Morning workouts improved sleep.", RecordedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if err := conversations.Append(ctx, "c1", []conversation.Message{
		{ID: "before", Item: json.RawMessage(`{"type":"message","role":"user","content":"I moved my workouts earlier."}`)},
		{ID: "capture", Item: json.RawMessage(`{"type":"message","role":"user","content":"I sleep better now."}`)},
		{ID: "after", Item: json.RawMessage(`{"type":"message","role":"assistant","content":"When do you work out now?"}`)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := episodes.LinkConversation(ctx, "e1", "c1", "capture"); err != nil {
		t.Fatal(err)
	}

	// A wiki written after the client connects must be visible without a restart.
	for _, change := range []wiki.Change{
		{ID: "workouts", Content: "# Morning exercise\n\nMorning workouts improved sleep.[^source]\n\n## Scheduling\n\nSee [[calendar|Meeting hours]].\n\n## References\n\n[^source]: episode:e1\n"},
		{ID: "calendar", Content: "# Meeting hours\n\nMeetings start at ten.[^source]\n\n## References\n\n[^source]: episode:e2\n"},
		{ID: "recovery", Content: "# Recovery\n\nEarlier training made it easier to drift off.[^source]\n\n## References\n\n[^source]: episode:e3\n"},
	} {
		if _, err := writer.Save(ctx, change); err != nil {
			t.Fatal(err)
		}
	}
	call := func(name string, args map[string]any, output any) {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if result.IsError {
			t.Fatalf("%s failed: %+v", name, result.Content)
		}
		data, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if name == "recall" {
			var envelope map[string]json.RawMessage
			if err := json.Unmarshal(data, &envelope); err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte(`"citation":`)) {
				t.Fatalf("recall returned a redundant episode citation: %s", data)
			}
			if envelope["results"] == nil || envelope["episodes"] != nil || envelope["matches"] != nil {
				t.Fatalf("unexpected recall envelope: %s", data)
			}
		}
		if err := json.Unmarshal(data, output); err != nil {
			t.Fatal(err)
		}
	}

	// An uncited note is immediately discoverable, even if no wiki matches.
	if err := episodes.Save(ctx, episode.Episode{ID: "e4", Content: "The lake sunrise was painted last year.", RecordedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	var direct recalltool.Output
	call("recall", map[string]any{"keywords": []string{"lake sunrise"}}, &direct)
	if len(direct.Results) != 1 || direct.Results[0].ID != "e4" {
		t.Fatalf("uncited source missing from recall: %+v", direct)
	}
	call("recall", map[string]any{"keywords": []string{"lake sunrise"}, "offset": 1}, &direct)
	if len(direct.Results) != 0 {
		t.Fatalf("wiki pagination repeated source notes: %+v", direct.Results)
	}

	wikiPassages := func(args map[string]any) recalltool.Output {
		var output recalltool.Output
		call("recall", args, &output)
		output.Results = slices.DeleteFunc(output.Results, func(r recalltool.Result) bool { return r.Type != "wiki_section" })
		return output
	}

	found := wikiPassages(map[string]any{"keywords": []string{"sleep"}})
	if found.Method != "keyword" || len(found.Results) != 1 {
		t.Fatalf("unexpected search result: %+v", found)
	}
	hit := found.Results[0]
	if hit.WikiID != "workouts" || hit.SectionID != "workouts:(Top)" || hit.Content != "Morning workouts improved sleep.[^source]" || hit.Citations["source"] != "episode:e1" || len(hit.Links) != 0 {
		t.Fatalf("wrong passage or citation: %+v", hit)
	}
	if len(requests) != 0 || !slices.Equal(hit.Match.MatchedBy, []string{"keyword"}) {
		t.Fatalf("keyword search used semantic search: %+v", hit)
	}

	found = wikiPassages(map[string]any{"query": query})
	if found.Method != "semantic" || len(found.Results) != 2 {
		t.Fatalf("unexpected semantic result: %+v", found)
	}
	semantic := found.Results[0].Match
	if found.Results[0].WikiID != "workouts" || !slices.Equal(semantic.MatchedBy, []string{"semantic"}) ||
		semantic.SemanticSimilarity == nil || *semantic.SemanticSimilarity != 1 || semantic.KeywordScore != nil {
		t.Fatalf("unexpected semantic match: %+v", found.Results[0])
	}
	if len(requests) != 3 {
		t.Fatalf("expected one query and both index backfills, got %d requests", len(requests))
	}
	if batch := <-requests; !slices.Equal(batch, []string{strings.ToLower(query)}) {
		t.Fatalf("unexpected query batch: %v", batch)
	}
	if batch := <-requests; len(batch) != 2 {
		t.Fatalf("expected both episode notes, got %v", batch)
	}
	if batch := <-requests; len(batch) != 4 {
		t.Fatalf("expected four wiki sections, got %v", batch)
	}

	call("recall", map[string]any{"query": "Watercolor at dawn"}, &direct)
	if len(direct.Results) != 1 || direct.Results[0].ID != "e4" ||
		!slices.Equal(direct.Results[0].Match.MatchedBy, []string{"semantic"}) || direct.Results[0].Match.KeywordScore != nil ||
		direct.Results[0].Match.SemanticSimilarity == nil || *direct.Results[0].Match.SemanticSimilarity != 1 {
		t.Fatalf("uncited paraphrase missed or scored incorrectly: %+v", direct)
	}
	if len(requests) != 1 || !slices.Equal(<-requests, []string{"watercolor at dawn"}) {
		t.Fatal("warm recall should embed only the query")
	}

	call("recall", map[string]any{"query": "Watercolor at dawn", "keywords": []string{"lake sunrise", "sleep"}}, &direct)
	episodeHits := func(hits []recalltool.Result) []recalltool.Result {
		var episodes []recalltool.Result
		for _, h := range hits {
			if h.Type == "episode" {
				episodes = append(episodes, h)
			}
		}
		return episodes
	}
	direct.Results = episodeHits(direct.Results)
	if len(direct.Results) != 2 || direct.Results[0].ID != "e4" || !slices.Equal(direct.Results[0].Match.MatchedBy, []string{"semantic", "keyword"}) ||
		!slices.Equal(direct.Results[0].Match.MatchedTerms, []string{"lake sunrise"}) || direct.Results[0].Match.KeywordScore == nil ||
		*direct.Results[0].Match.KeywordScore <= 0 || !slices.Equal(direct.Results[1].Match.MatchedBy, []string{"keyword"}) {
		t.Fatalf("wrong hybrid episode evidence: %+v", direct.Results)
	}
	if len(requests) != 1 {
		t.Fatal("hybrid recall embedded more than the query")
	}
	<-requests

	found = wikiPassages(map[string]any{"query": query, "keywords": []string{"sleep", "Meetings start"}})
	if found.Method != "hybrid" || len(found.Results) != 3 || found.Results[0].WikiID != "workouts" ||
		found.Results[1].WikiID != "recovery" || found.Results[2].WikiID != "calendar" {
		t.Fatalf("unexpected hybrid results: %+v", found)
	}
	strong := found.Results[0].Match
	related := found.Results[1].Match
	literal := found.Results[2].Match
	if !slices.Equal(strong.MatchedBy, []string{"semantic", "keyword"}) ||
		!slices.Equal(strong.MatchedTerms, []string{"sleep"}) || strong.KeywordScore == nil || *strong.KeywordScore != 1 ||
		!slices.Equal(related.MatchedBy, []string{"semantic"}) || related.KeywordScore == nil || *related.KeywordScore != 0 ||
		!slices.Equal(literal.MatchedBy, []string{"keyword"}) || literal.SemanticSimilarity == nil || *literal.SemanticSimilarity != 0 ||
		!slices.Equal(literal.MatchedTerms, []string{"Meetings start"}) {
		t.Fatalf("wrong hybrid match evidence: %+v, %+v, %+v", strong, related, literal)
	}
	if len(requests) != 1 {
		t.Fatalf("warm search should embed only the query, got %d requests", len(requests))
	}
	<-requests

	found = wikiPassages(map[string]any{"query": "Morning exercise"})
	if found.Method != "semantic" || len(found.Results) != 0 || len(requests) != 1 {
		t.Fatalf("query alone should match by meaning only: %+v", found)
	}
	<-requests

	found = wikiPassages(map[string]any{"keywords": []string{"Morning exercise"}})
	if found.Method != "keyword" || len(found.Results) != 1 || len(requests) != 0 {
		t.Fatalf("explicit title keyword should produce one keyword match: %+v", found)
	}
	titleHit := found.Results[0].Match
	if found.Results[0].SectionID != "workouts:(Top)" || !slices.Equal(titleHit.MatchedBy, []string{"keyword"}) ||
		titleHit.SemanticSimilarity != nil || titleHit.KeywordScore == nil || *titleHit.KeywordScore != 5 {
		t.Fatalf("title match should be attributed to the lead: %+v", titleHit)
	}

	scheduling := wikiPassages(map[string]any{"keywords": []string{"Scheduling"}})
	if len(scheduling.Results) != 1 || len(scheduling.Results[0].Links) != 1 {
		t.Fatalf("expected the scheduling passage and its outgoing link: %+v", scheduling)
	}
	link := scheduling.Results[0].Links[0]
	if link.WikiID != "calendar" || link.SourceSectionID != "workouts:Scheduling" || link.Label != "Meeting hours" || !link.Exists {
		t.Fatalf("wrong outgoing link: %+v", link)
	}
	var target getwiki.Output
	call("get_wiki", map[string]any{"ids": []string{link.WikiID}}, &target)
	if len(target.Wikis) != 1 || target.Wikis[0].Title != "Meeting hours" {
		t.Fatalf("could not follow recall link: %+v", target)
	}
	var linked getwiki.Output
	call("get_wiki", map[string]any{"ids": []string{hit.WikiID, "missing"}}, &linked)
	if len(linked.Wikis) != 1 || linked.Wikis[0].Title != "Morning exercise" || len(linked.Wikis[0].Links) != 1 || linked.Wikis[0].Links[0].WikiID != "calendar" ||
		len(linked.MissingIDs) != 1 || linked.MissingIDs[0] != "missing" {
		t.Fatalf("could not follow the link or detect a missing page: %+v", linked)
	}
	var source archive.Episode
	call("get_episode", map[string]any{"id": hit.Citations["source"]}, &source)
	if source.ID != "e1" || source.Content != "Morning workouts improved sleep." || source.ConversationID == "" || source.CapturedAfter == "" {
		t.Fatalf("episode did not resolve to archived evidence and provenance: %+v", source)
	}

	var excerpt getconversation.Output
	call("get_conversation", map[string]any{"conversation_id": source.ConversationID, "around_id": source.CapturedAfter, "before": 1}, &excerpt)
	messages := excerpt.Context.Messages
	if len(messages) != 2 || messages[0].ID != "before" || messages[1].ID != "capture" ||
		messages[1].Item["content"] != "I sleep better now." || !excerpt.Context.HasMoreAfter {
		t.Fatalf("capture point did not resolve to the requested transcript window: %+v", excerpt)
	}

	otherProcess := &wiki.FileStore{Directory: wikis.Directory, Embeddings: wiki.OpenAIEmbeddingsFromEnv()}
	pages, err := otherProcess.Get(ctx, []string{"workouts"})
	if err != nil {
		t.Fatal(err)
	}
	wikiPage := pages.Wikis[0]
	edited := strings.Replace(wikiPage.Content, "Morning workouts improved sleep.", "Morning workouts make afternoons harder.", 1)
	if _, err := otherProcess.Save(ctx, wiki.Change{ID: wikiPage.ID, Content: edited, ExpectedFingerprint: wikiPage.Fingerprint}); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 {
		t.Fatalf("save should embed only the changed section, got %d requests", len(requests))
	}
	if changed := <-requests; !slices.Equal(changed, []string{"Morning exercise\n(Top)\nMorning workouts make afternoons harder."}) {
		t.Fatalf("unexpected reindexed content: %q", changed)
	}
	found = wikiPassages(map[string]any{"query": query})
	if len(found.Results) != 1 || found.Results[0].WikiID != "recovery" || len(requests) != 1 {
		t.Fatalf("search should use the refreshed section vector: %+v", found)
	}

	<-requests
	var baseline []recalltool.Result
	for _, variant := range []string{"Quinn", "quinn", "QUINN"} {
		var out recalltool.Output
		call("recall", map[string]any{"query": variant}, &out)
		if got := <-requests; !slices.Equal(got, []string{"quinn"}) {
			t.Fatalf("%s embedded as %v", variant, got)
		}
		if len(out.Results) == 0 {
			t.Fatal("expected semantic hits")
		}
		if baseline == nil {
			baseline = out.Results
		} else if !reflect.DeepEqual(baseline, out.Results) {
			t.Fatalf("case changed scores or ranking: %+v vs %+v", baseline, out.Results)
		}
	}

	for _, invalid := range []mcp.CallToolParams{
		{Name: "recall", Arguments: map[string]any{}},
		{Name: "get_wiki", Arguments: map[string]any{"ids": []string{}}},
		{Name: "get_episode", Arguments: map[string]any{"id": "missing"}},
		{Name: "get_episode", Arguments: map[string]any{"id": "episode:"}},
		{Name: "get_conversation", Arguments: map[string]any{"conversation_id": source.ConversationID, "around_id": "missing"}},
	} {
		result, err := session.CallTool(ctx, &invalid)
		if err == nil && !result.IsError {
			t.Errorf("%s accepted invalid input: %v", invalid.Name, invalid.Arguments)
		}
	}
}
