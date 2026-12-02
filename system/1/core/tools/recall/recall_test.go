package recall

import (
	"context"
	archive "mem/system/2/core/episode"
	"mem/system/2/core/wiki"
	"slices"
	"testing"
)

type memoryArchive []archive.Episode

func (a memoryArchive) Read(context.Context, archive.Query) (archive.Result, error) {
	return archive.Result{Episodes: a}, nil
}

type memoryVectors map[string][]float32

func (v memoryVectors) Vectors(_ context.Context, texts map[string]string) (map[string][]float32, error) {
	result := make(map[string][]float32)
	for key, content := range texts {
		result[key] = v[content]
	}
	return result, nil
}

type memoryWikiSearch func(context.Context, wiki.SearchQuery) (wiki.SearchResult, error)

func (f memoryWikiSearch) Search(ctx context.Context, input wiki.SearchQuery) (wiki.SearchResult, error) {
	return f(ctx, input)
}

type testQueryModel struct{ calls int }

func (m *testQueryModel) Key() string { return "test" }
func (m *testQueryModel) Embed(context.Context, []string) ([][]float32, error) {
	m.calls++
	return [][]float32{{1, 0}}, nil
}

func TestRecallWithMemoryStores(t *testing.T) {
	const content = "Painted the lake at sunrise."
	archiveStore := archive.SearchStore{
		Reader:  memoryArchive{{ID: "e1", Content: content}},
		Vectors: memoryVectors{content: {1, 0}},
	}
	model := &testQueryModel{}
	wikis := memoryWikiSearch(func(ctx context.Context, input wiki.SearchQuery) (wiki.SearchResult, error) {
		v, err := input.QueryVector(ctx, nil)
		if err != nil || !slices.Equal(v, []float32{1, 0}) {
			t.Fatalf("prepared wiki query: %v, %v", v, err)
		}
		return wiki.SearchResult{Method: "semantic"}, nil
	})
	tool := Tool{Wikis: wikis, Episodes: archiveStore, Model: model}
	result, err := tool.Execute(context.Background(), Input{Query: "Watercolor at dawn"})
	if err != nil || len(result.Results) != 1 || result.Results[0].ID != "e1" ||
		!slices.Equal(result.Results[0].Match.MatchedBy, []string{"semantic"}) || model.calls != 1 {
		t.Fatalf("in-memory recall: %+v, %v, embed calls %d", result, err, model.calls)
	}
}

func TestCombinedRecallPage(t *testing.T) {
	notes := memoryArchive{}
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		notes = append(notes, archive.Episode{ID: id, Content: "paper " + id})
	}
	wikis := memoryWikiSearch(func(_ context.Context, q wiki.SearchQuery) (wiki.SearchResult, error) {
		if q.Offset != 0 || q.Limit != 0 {
			t.Fatalf("wiki store paginated before ranking: %+v", q)
		}
		return wiki.SearchResult{Method: "keyword", Matches: []wiki.Match{{Wiki: wiki.Wiki{ID: "w"}, Sections: []wiki.SectionMatch{{ID: "w:(Top)", Text: "First", MatchedBy: []string{"keyword"}, MatchedKeywords: []string{"paper"}}, {ID: "w:History", Text: "Second", MatchedBy: []string{"keyword"}, MatchedKeywords: []string{"paper"}}}}}}, nil
	})
	tool := Tool{Wikis: wikis, Episodes: archive.SearchStore{Reader: notes}}
	run := func(in Input) Output {
		t.Helper()
		in.Keywords = []string{"paper"}
		out, err := tool.Execute(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	all := run(Input{})
	if all.TotalMatching != 8 || len(all.Results) != 8 || all.HasMore {
		t.Fatalf("unlimited recall: %+v", all)
	}
	for offset := 0; offset < all.TotalMatching; {
		page := run(Input{Limit: 2, Offset: offset})
		count := len(page.Results)
		if count != min(2, all.TotalMatching-offset) {
			t.Fatalf("combined count: %d", count)
		}
		for i, hit := range page.Results {
			want := all.Results[offset+i]
			if hit.Rank != offset+i+1 || hit.Type != want.Type || hit.ID != want.ID || hit.SectionID != want.SectionID {
				t.Fatalf("page hit %+v, want %+v", hit, want)
			}
		}
		offset += count
		if page.HasMore != (offset < all.TotalMatching) || page.HasMore && (page.NextOffset == nil || *page.NextOffset != offset) {
			t.Fatalf("continuation: %+v", page)
		}
	}
	empty := run(Input{Offset: all.TotalMatching + 1})
	if len(empty.Results) != 0 || empty.HasMore {
		t.Fatal("expected empty final page")
	}

	for _, input := range []Input{{Limit: -1}, {Offset: -1}} {
		input.Keywords = []string{"paper"}
		if _, err := tool.Execute(context.Background(), input); err == nil {
			t.Fatalf("accepted invalid input: %+v", input)
		}
	}

}

func TestStrongEpisodePrecedesWeakWiki(t *testing.T) {
	weak, strong := 0.4, 0.9
	w := wiki.Match{Sections: []wiki.SectionMatch{{MatchedBy: []string{"semantic"}, SemanticSimilarity: &weak}}}
	e := archive.Match{MatchedBy: []string{"semantic"}, SemanticSimilarity: &strong}
	hits := rankMatches([]wiki.Match{w}, []archive.Match{e})
	if len(hits) != 2 || hits[0].Type != "episode" {
		t.Fatalf("lost stronger episode: %+v", hits)
	}
}
