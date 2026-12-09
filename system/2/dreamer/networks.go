package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"mem/system/2/core/network"
)

type networkSummary struct {
	ID            string     `json:"id"`
	Pending       int        `json:"pending_episodes"`
	OldestPending *time.Time `json:"oldest_pending"`
	Wikis         int        `json:"wikis"`
}

func (s *supervisor) token(id string) string {
	if s.secret == nil {
		return ""
	}
	return network.Issue(s.secret, id, 6*time.Hour)
}

func (s *supervisor) nextNetworkWake(ctx context.Context) (trigger, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.networksURL, nil)
	if err != nil {
		return trigger{}, false, err
	}
	req.Header.Set("Authorization", "Bearer "+string(s.secret))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return trigger{}, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return trigger{}, false, fmt.Errorf("System2 returned %s", resp.Status)
	}
	var networks []networkSummary
	if err := json.NewDecoder(resp.Body).Decode(&networks); err != nil {
		return trigger{}, false, err
	}
	now := time.Now().UTC()
	for _, n := range networks {
		if n.Pending == 0 || n.OldestPending == nil {
			continue
		}
		if wake, due := s.checkEpisodes(now, n.Pending, *n.OldestPending); due {
			wake.Network = n.ID
			return wake, true, nil
		}
	}
	for _, n := range networks {
		if n.Wikis == 0 {
			continue
		}
		next, seen := s.networkWikis[n.ID]
		if !seen {
			s.networkWikis[n.ID] = now.Add(s.wikiInterval)
			continue
		}
		if now.Before(next) {
			continue
		}
		s.networkWikis[n.ID] = now.Add(s.wikiInterval)
		return trigger{At: now, Dreamer: wikiMaintenance, Reason: "wiki_interval", Network: n.ID}, true, nil
	}
	return trigger{}, false, nil
}
