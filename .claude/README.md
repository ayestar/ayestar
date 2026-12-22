# Ayestar for Claude Code

From the repo root, run:

```text
/plugin marketplace add ~/Desktop/mem/.claude
/plugin install ayestar@ayestar
```

Or, without installing: `claude --plugin-dir ./.claude`.

The plugin loads the Ayestar memory skill at session start. It uses the same
MCP server and memory store as the Codex plugin.

When capture is on (see below), background hooks upload new transcript items and
link successful `remember` calls to their source conversation. Subagent transcripts have their own
conversation IDs. Capture uses Python 3.9+ on macOS or Linux and keeps a local
cursor for each transcript, so later hooks can retry an interrupted upload.

## Account and network

Run `npx ayestar login` once for both local plugins. This installs the Codex
adapter and signs in without enabling capture. Requires Node 18+ and Python
3.9+ on macOS or Linux. Keep the plugin hooks enabled for conversation routing.

Create a network in the portal or with `npx ayestar network create work`.
Run `npx ayestar network list` to see your networks. Set the default in the
portal or with `npx ayestar network default work`. To override the default
for a new session, run `AYESTAR_NETWORK=work claude`.
Members of a shared network can read saved conversations there. A resumed conversation keeps its original network on this computer.

## Conversation capture (optional, off by default)

Memory works without capture: the agent saves short notes with `remember` and
finds them with `recall`. Capture adds the original conversation behind those
notes, so `get_conversation` can show exactly what was said.

Choose a setting for both plugins after login.

```sh
npx ayestar capture on
npx ayestar capture off
```

The login is saved in `~/.config/ayestar/agent-login.json` and shared with the
Codex plugin. If it expires, Claude Code says so at session start.

- **Include tool output** (`/plugin configure ayestar@ayestar`) also sends tool output.
- A self-hosted server without login can use `/plugin configure ayestar@ayestar`
  → **Save conversation transcripts**, or `AYESTAR_CAPTURE=conversation`.
- `AYESTAR_CAPTURE=full` also sends tool output (command output, file contents,
  fetched pages). `AYESTAR_CAPTURE=off` turns capture off.
- `AYESTAR_CAPTURE` overrides the plugin setting. To exclude a work repo, put
  `export AYESTAR_CAPTURE=off` in its `.envrc` (direnv) or start the agent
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
Ayestar server serves users with and without it.

**Where it goes**: the hosted Ayestar server by default. Set `AYESTAR_URL` to your self-hosted MCP URL to use it instead.
