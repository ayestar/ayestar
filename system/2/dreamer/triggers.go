package main

import (
	"time"

	"mem/system/2/core/episode/pending"
)

type trigger struct {
	At      time.Time `json:"at"`
	Dreamer string    `json:"dreamer"`
	Reason  string    `json:"reason"`
	Pending int       `json:"pending_episodes,omitempty"`
}

type supervisor struct {
	episodeCount int
	episodeAge   time.Duration
	wikiInterval time.Duration
	nextWiki     time.Time
}

func (s *supervisor) checkEpisodes(now time.Time, refs []pending.Reference) (trigger, bool) {
	var reason string
	switch {
	case len(refs) >= s.episodeCount:
		reason = "episode_count"
	case len(refs) > 0 && now.Sub(refs[0].RecordedAt) >= s.episodeAge:
		reason = "episode_age"
	default:
		return trigger{}, false
	}
	return trigger{At: now, Dreamer: "episode_reconciliation", Reason: reason, Pending: len(refs)}, true
}

func (s *supervisor) checkWikis(now time.Time) (trigger, bool) {
	if now.Before(s.nextWiki) {
		return trigger{}, false
	}
	s.nextWiki = now.Add(s.wikiInterval)
	return trigger{At: now, Dreamer: "wiki_maintenance", Reason: "wiki_interval"}, true
}
