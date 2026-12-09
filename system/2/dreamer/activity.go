package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"mem/system/2/core/activity"
)

// send event to endpoint
func recordEvent(endpoint, token string, event activity.Event) {
	data, err := json.Marshal(event)
	var req *http.Request
	if err == nil {
		req, err = http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(data))
	}
	if err == nil {
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		client := http.Client{Timeout: 3 * time.Second}
		var resp *http.Response
		resp, err = client.Do(req)
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusNoContent {
				err = fmt.Errorf("HTTP %s", resp.Status)
			}
		}
	}
	if err != nil {
		log.Printf("record Dreamer %s (%s): %v", event.Status, event.RunID, err)
	}
}

func shortReport(text string) string {
	const limit = 8000
	runes := []rune(strings.TrimSpace(text))
	if len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return string(runes)
}

func openCodeResult(dir, endpoint, token string, event *activity.Event) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	api := func(out any, args ...string) error {
		cmd := exec.CommandContext(ctx, "opencode", append([]string{"api", "--standalone"}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(cmd.Environ(), "SYSTEM2_MCP_URL="+endpoint, "SYSTEM2_TOKEN="+token)
		data, err := cmd.Output()
		if err != nil {
			return err
		}
		return json.Unmarshal(data, out)
	}
	var sessions struct {
		Data []struct {
			ID       string
			Agent    string
			Location struct{ Directory string }
			Cost     *float64
			Model    struct{ ProviderID, ID string }
		}
	}
	if err := api(&sessions, "session.list", "--param", "directory="+dir, "--param", "limit=1"); err != nil {
		return err
	}
	if len(sessions.Data) != 1 || sessions.Data[0].Agent != "dreamer" || sessions.Data[0].Location.Directory != dir {
		return fmt.Errorf("no matching Dreamer session")
	}
	session := sessions.Data[0]
	event.SessionID, event.CostUSD = session.ID, session.Cost
	if session.Model.ID != "" {
		event.Model = session.Model.ProviderID + "/" + session.Model.ID
	}
	var messages struct {
		Data []struct {
			Type    string
			Content []struct{ Type, Text string }
		}
	}
	path := "/api/session/" + url.PathEscape(session.ID) + "/message?limit=2"
	if err := api(&messages, "GET", path); err != nil {
		return err
	}
	for _, m := range messages.Data {
		if m.Type != "assistant" {
			continue
		}
		var parts []string
		for _, p := range m.Content {
			if p.Type == "text" {
				parts = append(parts, p.Text)
			}
		}
		event.Report = shortReport(strings.Join(parts, "\n"))
		break
	}
	return nil
}
