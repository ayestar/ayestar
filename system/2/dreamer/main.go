package main

import (
	"context"
	"flag"
	"log"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	var s supervisor
	s.endpoint = os.Getenv("SYSTEM2_MCP_URL")
	if s.endpoint == "" {
		s.endpoint = "http://127.0.0.1:8081/mcp"
	}

	flag.StringVar(&s.harness, "harness", "opencode", "Dreamer harness: opencode, claude, or none for events only")
	flag.StringVar(&s.model, "model", "openai/gpt-6-luna", "model override (OpenCode: provider/model; Claude: model ID)")
	flag.DurationVar(&s.poll, "poll", time.Minute, "interval between System2 queue checks")
	flag.IntVar(&s.episodeCount, "episode-count", 5, "trigger at this many available pending episodes")
	flag.DurationVar(&s.episodeAge, "episode-age", 30*time.Minute, "trigger when the oldest available episode reaches this age")
	flag.DurationVar(&s.wikiInterval, "wiki-interval", 24*time.Hour, "time between wiki maintenance triggers")
	flag.Parse()
	if s.poll <= 0 || s.episodeCount <= 0 || s.episodeAge <= 0 || s.wikiInterval <= 0 {
		log.Fatal("poll, episode-count, episode-age and wiki-interval must be positive")
	}

	switch s.harness {
	case "opencode", "claude":
		if _, err := exec.LookPath(s.harness); err != nil {
			log.Fatal(err)
		}
	case "none":
	default:
		log.Fatalf("unknown harness %q (choose opencode, claude, or none)", s.harness)
	}

	historyURL, err := url.JoinPath(s.endpoint, "..", "dreamer-events")
	if err != nil {
		log.Fatal(err)
	}
	s.historyURL = historyURL
	if secret := os.Getenv("SYSTEM2_SECRET"); secret != "" {
		s.secret = []byte(secret)
		if s.networksURL, err = url.JoinPath(s.endpoint, "..", "networks"); err != nil {
			log.Fatal(err)
		}
		s.networkWikis = map[string]time.Time{}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s.run(ctx)
}
