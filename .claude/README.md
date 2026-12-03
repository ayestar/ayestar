# System1 for Claude Code

Start System1 at `http://127.0.0.1:8080/mcp`, or set `SYSTEM1_URL` to its MCP URL
(for example `http://100.89.133.110:8080/mcp`). From the repo root, run:

```text
/plugin marketplace add ~/Desktop/mem/.claude
/plugin install system1@mem-local
```

Or, without installing: `claude --plugin-dir ./.claude`.

The plugin loads the System1 memory skill at session start. It uses the same
MCP server and memory store as the Codex plugin.

When capture is on (see below), background hooks upload new transcript items and
link successful `remember` calls to their source conversation. Subagent transcripts have their own
conversation IDs. Capture uses Python 3.9+ on macOS or Linux and keeps a local
cursor for each transcript, so later hooks can retry an interrupted upload.

## Conversation capture (optional, off by default)

Memory works without capture: the agent saves short notes with `remember` and
finds them with `recall`. Capture adds the original conversation behind those
notes, so `get_conversation` can show exactly what was said.

**Turn it on**
- In Claude Code: `/config` → System1 → **Save conversation transcripts**
  (and optionally **Include tool output**). You're also asked when you enable
  the plugin.
- Or set `SYSTEM1_CAPTURE=conversation` in your shell profile.
- `SYSTEM1_CAPTURE=full` also sends tool output (command output, file contents,
  fetched pages). `SYSTEM1_CAPTURE=off` turns capture off.
- `SYSTEM1_CAPTURE` overrides the plugin setting. To exclude a work repo, put
  `export SYSTEM1_CAPTURE=off` in its `.envrc` (direnv) or start the agent
  with it set.

**What is sent.** Your messages and the agent's replies, the names and inputs of
tools it called (long inputs are shortened), and links between `remember` notes
and the point in the conversation where they were made. Tool output, images and
attached files are replaced with a short placeholder unless capture is `full`.
Hidden reasoning and system instructions are never sent.

**Before it leaves this computer**, likely credentials are replaced with
`[REDACTED:kind]`: API keys (OpenAI, Anthropic, Stripe, GitHub, AWS, Google,
Slack), bearer tokens, JWTs, private keys, passwords in URLs, and values
assigned to names such as `*_TOKEN`, `*_SECRET`, `password`. This catches common
formats, not every secret.

**When it is off**, the capture hooks exit before opening the transcript. Nothing
is read and nothing is sent. Capture is decided on each user's computer, so one
System1 server serves users with and without it.

**Where it goes**: the System1 server in this plugin's `.mcp.json`.
