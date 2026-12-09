package main

import (
	"time"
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
	Network string    `json:"network,omitempty"`
}

// return a dreamer episode-reconciler trigger if there are valid episodes
func (s *supervisor) checkEpisodes(now time.Time, count int, oldest time.Time) (trigger, bool) {
	var reason string
	switch {
	case count >= s.episodeCount:
		reason = "episode_count"
	case count > 0 && now.Sub(oldest) >= s.episodeAge:
		reason = "episode_age"
	default:
		return trigger{}, false
	}
	return trigger{At: now, Dreamer: episodeReconciliation, Reason: reason, Pending: count}, true
}

// return a dreamer wiki-maintainer trigger if its time, as determined by the specified interval
func (s *supervisor) checkWikis(now time.Time) (trigger, bool) {
	if now.Before(s.nextWiki) {
		return trigger{}, false
	}
	s.nextWiki = now.Add(s.wikiInterval)
	return trigger{At: now, Dreamer: wikiMaintenance, Reason: "wiki_interval"}, true
}
