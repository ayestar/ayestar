# System1 for Claude Code

Start System1 at `http://127.0.0.1:8080/mcp`, or set `SYSTEM1_URL` to its MCP URL
(for example `http://100.89.133.110:8080/mcp`). From the repo root, run:

```sh
claude --plugin-dir ./.claude
```

The plugin loads the System1 memory skill at session start. It uses the same
MCP server and memory store as the Codex plugin.

Background hooks upload new transcript items and link successful `remember`
calls to their source conversation. Subagent transcripts have their own
conversation IDs. Capture uses Python 3.9+ on macOS or Linux and keeps a local
cursor for each transcript, so later hooks can retry an interrupted upload.
