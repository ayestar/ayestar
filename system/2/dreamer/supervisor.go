package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log"
	"os"
	"time"

	"mem/system/2/core/activity"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type supervisor struct {
	endpoint     string
	historyURL   string
	harness      string
	model        string
	poll         time.Duration
	episodeCount int
	episodeAge   time.Duration
	wikiInterval time.Duration
	nextWiki     time.Time
	secret       []byte // secret the supervisor sends to the dreamers to connect to the mcp
	networksURL  string
	networkWikis map[string]time.Time
}

// run this bitch!
func (s *supervisor) run(ctx context.Context) {
	client := mcp.NewClient(&mcp.Implementation{Name: "dreamer-supervisor", Version: "0.1.0"}, nil)
	events := json.NewEncoder(os.Stdout)
	pollTimer := time.NewTimer(0)
	defer pollTimer.Stop()
	s.nextWiki = time.Now().Add(s.wikiInterval)
	log.Printf("checking %s every %s; episodes: queue depth >= %d or oldest age >= %s; wiki interval: %s; Dreamer harness: %s", s.endpoint, s.poll, s.episodeCount, s.episodeAge, s.wikiInterval, s.harness)
	var finished chan error
	var active string
	var waitingWiki *trigger
	startRun := func(wake trigger) {
		active = wake.Dreamer
		finished = make(chan error, 1)
		log.Printf("starting %s with %s (%s)", active, s.harness, wake.Reason)
		go func(done chan<- error) {
			done <- s.runOnce(ctx, wake)
		}(finished)
	}
	handleWake := func(wake trigger) {
		if err := events.Encode(wake); err != nil {
			log.Fatal(err)
		}
		if ctx.Err() != nil {
			return
		}
		switch {
		case s.harness == "none":
			recordEvent(s.historyURL, s.token(wake.Network), activity.Event{At: wake.At, RunID: rand.Text(), Dreamer: wake.Dreamer, Reason: wake.Reason, Pending: wake.Pending, Status: "triggered"})
		case finished == nil:
			startRun(wake)
		case wake.Dreamer == wikiMaintenance && active == episodeReconciliation && waitingWiki == nil:
			waitingWiki = &wake
		}
	}
	for {
		select {
		case <-ctx.Done():
			if finished != nil {
				<-finished
			}
			return
		case err := <-finished:
			if err != nil {
				log.Printf("%s failed: %v", active, err)
			} else {
				log.Printf("%s finished", active)
			}
			finished = nil
			if waitingWiki != nil && ctx.Err() == nil {
				startRun(*waitingWiki)
				waitingWiki = nil
			}
		case <-pollTimer.C:
			pollTimer.Reset(s.poll)
			if s.secret != nil {
				if finished != nil {
					continue
				}
				wake, due, err := s.nextNetworkWake(ctx)
				if err != nil {
					if ctx.Err() == nil {
						log.Printf("checking networks: %v", err)
					}
				} else if due {
					handleWake(wake)
				}
				continue
			}
			out, err := listPending(ctx, client, s.endpoint)
			if err != nil {
				if ctx.Err() == nil {
					log.Printf("checking System2: %v", err)
				}
				continue
			}
			var oldest time.Time
			if len(out.References) > 0 {
				oldest = out.References[0].RecordedAt
			}
			if event, due := s.checkEpisodes(out.CurrentTime, len(out.References), oldest); due {
				handleWake(event)
			}
			if event, due := s.checkWikis(time.Now().UTC()); due {
				handleWake(event)
			}
		}
	}
}
