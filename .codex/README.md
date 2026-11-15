# System1

Codex plugin with the memory skill, session-start hook, and local MCP connection.
The MCP server must be running at `http://127.0.0.1:8080/mcp`.

The hook loads the bundled skill on startup, resume, clear, fork, and compaction.
Review/trust it once in `/hooks` after installing or changing the hook.

For this checkout, the plugin is registered as `system1@mem-local` in the personal
marketplace. Install or refresh it with:

```sh
codex plugin add system1@mem-local
```

Plugin installs use a cached copy. Refresh the installation after changing this
source; edit the source here rather than files under `~/.codex/plugins/cache/`.

The native `.codex-plugin/plugin.json` format is required for hook loading by
the current Codex runtime. The portable manifest format currently skips hooks.

Conversation capture runs as native asynchronous command hooks. Codex continues
while the hooks read and upload new transcript items; it does not wait for
capture's file lock, parsing, or HTTP requests. The memory-guidance hook still
loads the bundled instructions at session startup.

Capture runs around model requests, after tool calls, before compaction, and
when a turn stops or is interrupted. Hidden reasoning and system/developer
instructions are excluded. Each transcript has its own cursor and lock under
`$CODEX_HOME/system1-capture/`, so concurrent hooks upload its items in transcript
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
