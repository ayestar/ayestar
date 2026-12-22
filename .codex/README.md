# Ayestar

Codex plugin with the memory skill, session-start hook, and local MCP connection.
For a local single-network server, run `npx ayestar setup` once and set `AYESTAR_URL` to its MCP URL.

The hook loads the bundled skill on startup, resume, clear, fork, and compaction.
Review/trust it once in `/hooks` after installing or changing the hook.

For this checkout, the plugin is registered as `ayestar@ayestar` in the personal
marketplace. Install or refresh it with:

```sh
codex plugin add ayestar@ayestar
```

Plugin installs use a cached copy. Refresh the installation after changing this
source; edit the source here rather than files under `~/.codex/plugins/cache/`.

The native `.codex-plugin/plugin.json` format is required for hook loading by
the current Codex runtime. The portable manifest format currently skips hooks.

When capture is on (see below), it runs as native asynchronous command hooks. Codex continues
while the hooks read and upload new transcript items; it does not wait for
capture's file lock, parsing, or HTTP requests. The memory-guidance hook still
loads the bundled instructions at session startup.

Capture runs around model requests, after tool calls, before compaction, and
when a turn stops or is interrupted. Hidden reasoning and system/developer
instructions are excluded. Each transcript has its own cursor and lock under
`$CODEX_HOME/ayestar-capture/`, so concurrent hooks upload its items in transcript
order without rereading the entire file. Child conversations use their own IDs.

Capture derives episode references from recorded remember results, including
Codex's nested MCP tool events. It uploads the preceding dialogue before
attaching `conversation_id` and `captured_after` to an episode. Hook execution
order does not determine the capture point. The model still supplies only
`content`.

A failed upload leaves the cursor before that batch for a later hook to retry.
Codex cancels unfinished asynchronous hooks when a session ends; a subsequent
hook can resume from the saved cursor. There is no persistent background daemon.

The transcript parser is Codex-specific and may need updating when Codex changes
its transcript format. After source changes, restart the MCP server, refresh the
plugin, and review the updated capture hooks in `/hooks` before using them.

## Account and network

Run `npx ayestar login` once for both local plugins. This installs the Codex
adapter and signs in without enabling capture. Requires Node 18+ and Python
3.9+ on macOS or Linux. Keep the plugin hooks enabled for conversation routing.

Create a network in the portal or with `npx ayestar network create work`.
Run `npx ayestar network list` to see your networks. Set the default in the
portal or with `npx ayestar network default work`. To override the default
for a new session, run `AYESTAR_NETWORK=work codex --no-daemon`. Without
`--no-daemon`, Codex's shared background server ignores the shell's
`AYESTAR_NETWORK` and uses the default network.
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
Claude Code plugin. If it expires, Codex says so after your first message.

- A self-hosted server without login can use `AYESTAR_CAPTURE=conversation`
  in your shell profile (Codex hooks inherit the environment Codex starts with).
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
