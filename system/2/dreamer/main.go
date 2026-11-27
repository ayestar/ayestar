package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	listpending "mem/system/2/core/tools/list_pending_episodes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// use system2 mcp to list pending episodes
func listPending(ctx context.Context, client *mcp.Client, endpoint string) (listpending.Output, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// create mcp session
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint}, nil)
	if err != nil {
		return listpending.Output{}, err
	}
	defer session.Close()

	// call list_pending tool
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: listpending.Name, Arguments: listpending.Input{}})
	if err != nil {
		return listpending.Output{}, err
	}
	if result.IsError {
		return listpending.Output{}, fmt.Errorf("%s failed: %v", listpending.Name, result.Content)
	}
	var out listpending.Output
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, err
	}
	if out.CurrentTime.IsZero() || out.References == nil {
		return out, fmt.Errorf("incomplete %s response", listpending.Name)
	}
	log.Printf("pending episode count: %d", len(out.References))
	return out, nil
}

func main() {
	endpoint := os.Getenv("SYSTEM2_MCP_URL")
	if endpoint == "" {
		endpoint = "http://127.0.0.1:8081/mcp"
	}

	var s supervisor
	poll := flag.Duration("poll", time.Minute, "interval between System2 queue checks")
	flag.IntVar(&s.episodeCount, "episode-count", 5, "trigger at this many available pending episodes")
	flag.DurationVar(&s.episodeAge, "episode-age", 30*time.Minute, "trigger when the oldest available episode reaches this age")
	flag.DurationVar(&s.wikiInterval, "wiki-interval", 24*time.Hour, "time between wiki maintenance triggers")
	flag.Parse()
	if *poll <= 0 || s.episodeCount <= 0 || s.episodeAge <= 0 || s.wikiInterval <= 0 {
		log.Fatal("poll, episode-count, episode-age and wiki-interval must be positive")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := mcp.NewClient(&mcp.Implementation{Name: "dreamer-supervisor", Version: "0.1.0"}, nil)
	events := json.NewEncoder(os.Stdout)
	ticker := time.NewTicker(*poll)
	defer ticker.Stop()
	s.nextWiki = time.Now().Add(s.wikiInterval)
	log.Printf("checking %s every %s; episodes: queue depth >= %d or oldest age >= %s; wiki interval: %s", endpoint, *poll, s.episodeCount, s.episodeAge, s.wikiInterval)
	for {
		out, err := listPending(ctx, client, endpoint)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Printf("checking System2: %v", err)
		} else {
			if event, due := s.checkEpisodes(out.CurrentTime, out.References); due {
				if err := events.Encode(event); err != nil {
					log.Fatal(err)
				}
			}
			if event, due := s.checkWikis(time.Now().UTC()); due {
				if err := events.Encode(event); err != nil {
					log.Fatal(err)
				}
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
