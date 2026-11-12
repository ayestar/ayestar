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
