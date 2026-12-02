package episode

import "testing"

func TestEpisodeRankingPrefersDistinctiveWords(t *testing.T) {
	records := []Episode{
		{ID: "1", Content: "Alex painted a sunset."},
		{ID: "2", Content: "Alex used paint on a city sketch."},
		{ID: "3", Content: "Alex bought some paint."},
		{ID: "4", Content: "Alex painted the sunrise last year."},
	}
	got := matchingEpisodes(records, []string{"Alex", "paint", "sunrise"}, nil)
	if len(got) != len(records) || got[0].ID != "4" {
		t.Fatalf("unexpected ranked notes: %+v", got)
	}
	if got := matchingEpisodes(records, []string{"the sunrise"}, nil); len(got) != 1 || got[0].ID != "4" {
		t.Fatalf("expected literal phrase match: %+v", got)
	}
	if got := matchingEpisodes(records, []string{"rising"}, nil); len(got) != 0 {
		t.Fatalf("unrelated notes: %+v", got)
	}
}
