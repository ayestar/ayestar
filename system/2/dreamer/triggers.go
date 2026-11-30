package main

import (
	"time"

	"mem/system/2/core/episode/pending"
)

const (
	episodeReconciliation = "episode_reconciliation"
	wikiMaintenance       = "wiki_maintenance"
)

type trigger struct {
	At      time.Time `json:"at"`
	Dreamer string    `json:"dreamer"`
	Reason  string    `json:"reason"`
	Pending int       `json:"pending_episodes,omitempty"`
}

// return a dreamer episode-reconciler trigger if there are valid episodes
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
	return trigger{At: now, Dreamer: episodeReconciliation, Reason: reason, Pending: len(refs)}, true
}

// return a dreamer wiki-maintainer trigger if its time, as determined by the specified interval
func (s *supervisor) checkWikis(now time.Time) (trigger, bool) {
	if now.Before(s.nextWiki) {
		return trigger{}, false
	}
	s.nextWiki = now.Add(s.wikiInterval)
	return trigger{At: now, Dreamer: wikiMaintenance, Reason: "wiki_interval"}, true
}
