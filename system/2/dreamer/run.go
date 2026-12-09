package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"mem/system/2/core/activity"
)

//go:embed opencode.json
var openCodeConfig []byte

// trigger a dreamer run
func (s *supervisor) runOnce(ctx context.Context, wake trigger) error {
	start := time.Now().UTC()
	run := activity.Event{
		At: start, RunID: rand.Text(), Dreamer: wake.Dreamer, Reason: wake.Reason,
		Pending: wake.Pending, Harness: s.harness, Model: s.model, Status: "started",
	}
	token := s.token(wake.Network)
	recordEvent(s.historyURL, token, run)

	err := runDreamer(ctx, s.harness, s.model, s.endpoint, token, &run)
	run.At = time.Now().UTC()
	run.StartedAt = &start
	run.Status = "completed"
	if err != nil {
		run.Status = "failed"
		if run.Report == "" {
			run.Report = shortReport(err.Error())
		}
	}
	if ctx.Err() != nil {
		run.Status = "canceled"
	}
	recordEvent(s.historyURL, token, run)
	return err
}

// run a dreamer
func runDreamer(ctx context.Context, harness, model, endpoint, token string, event *activity.Event) error {
	var assignment string
	switch event.Dreamer {

	// these are the commands passed to the agents
	case episodeReconciliation:
		assignment = "Reconcile pending episodes."
	case wikiMaintenance:
		assignment = "Maintain existing wikis."
	default:
		return fmt.Errorf("unknown Dreamer assignment %q", event.Dreamer)
	}
	dir, err := os.MkdirTemp("", "mem-dreamer-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	var args []string
	switch harness {
	case "opencode":
		if err := os.WriteFile(filepath.Join(dir, "opencode.json"), openCodeConfig, 0600); err != nil {
			return err
		}
		args = []string{"run", "--standalone", "--agent", "dreamer"}
	case "claude":
		config, err := json.Marshal(map[string]any{"mcpServers": map[string]any{
			"system2": map[string]any{"type": "http", "url": endpoint, "headers": map[string]string{"Authorization": "Bearer " + token}},
		}})
		if err != nil {
			return err
		}
		args = []string{"--bare", "--strict-mcp-config", "--mcp-config", string(config),
			"--tools", "", "--allowedTools", "mcp__system2__*", "--permission-mode", "dontAsk",
			"--no-session-persistence", "--print", "--output-format", "json"}
	}
	if model != "" {
		args = append(args, "--model", model)
	}

	cmd := exec.CommandContext(ctx, harness, append(args, "--", assignment)...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "SYSTEM2_MCP_URL="+endpoint, "SYSTEM2_TOKEN="+token)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second

	var claudeOutput bytes.Buffer
	if harness == "claude" {
		cmd.Stdout = &claudeOutput
	}

	runErr := cmd.Run()

	switch harness {
	case "opencode":
		if err := openCodeResult(dir, endpoint, token, event); err != nil {
			log.Printf("read OpenCode run metadata: %v", err)
		}
	case "claude":
		var result struct {
			Result     string
			IsError    bool                       `json:"is_error"`
			SessionID  string                     `json:"session_id"`
			Cost       *float64                   `json:"total_cost_usd"`
			ModelUsage map[string]json.RawMessage `json:"modelUsage"`
		}
		if decodeErr := json.Unmarshal(claudeOutput.Bytes(), &result); decodeErr != nil {
			log.Printf("read Claude run metadata: %v", decodeErr)
			fmt.Fprint(os.Stderr, claudeOutput.String())
			break
		}
		fmt.Fprintln(os.Stderr, result.Result)
		event.Report, event.CostUSD, event.SessionID = shortReport(result.Result), result.Cost, result.SessionID
		if len(result.ModelUsage) == 1 {
			for model := range result.ModelUsage {
				event.Model = model
			}
		}
		if runErr == nil && result.IsError {
			runErr = fmt.Errorf("Claude returned an error result")
		}
	}
	return runErr
}
