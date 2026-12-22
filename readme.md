# ayestar

a cross-platform memory system for agents.

one memory shared across claude code, codex, claude.ai, chatgpt, and anything else that speaks mcp.
hosted at [ayestar.com](https://www.ayestar.com). this repo is the whole thing, so you can run it yourself too.


## how it works

**fast memory** (`system/1`)

a fast fact recall system and a subconscious nudger.
agents save short episodic memories as things happen, and recall them later. exposed to agents via plugin or straight mcp.

**long term memory** (`system/2`)

dreaming, memory reconciliation, and knowledge graph building.
reads episodic memories and maintains wikis. rewires connections, merges and emphasizes memories. every wiki claim cites the episode it came from.

**portal** (`portal/`)

manage your memory networks and browse, search, and edit their wikis.


## what's in here

- `system/1` - fast memory mcp server (go)
- `system/2` - long term memory mcp server and the dreamer agent (go)
- `portal/` - wiki portal (node)
- `cli/` - `npx ayestar login`. shared login, memory networks, and optional capture for both plugins
- `.claude/` - claude code plugin
- `.codex/` - codex plugin

each folder has its own readme with more.


## local coding agents

install the Claude Code or Codex plugin, then sign in once on this computer.
the [CLI](cli/README.md) needs Node 18+ and Python 3.9+ on macOS or Linux.

```sh
npx ayestar login
npx ayestar network create work
AYESTAR_NETWORK=work claude
AYESTAR_NETWORK=work codex --no-daemon
```

list networks with `npx ayestar network list`. set your default in the portal
or with `npx ayestar network default work`. use `AYESTAR_NETWORK` to override
it for a new session. codex needs `--no-daemon` for this, since its shared
background server ignores the shell's environment.

## transcript capture

the plugins can optionally save your conversation transcripts so memories can cite the original conversation.
it's off by default. use `npx ayestar capture on` or `npx ayestar capture off`. likely secrets get removed on your computer before anything is sent. see [privacy.md](privacy.md).


## license

the server and portal are [AGPL-3.0](LICENSE).

the claude code plugin (`.claude/`), the codex plugin (`.codex/`), and the cli (`cli/`) are [Apache-2.0](cli/LICENSE). each of those folders has its own `LICENSE`.

contributing requires signing a [CLA](CONTRIBUTING.md).

"Ayestar" and the A* mark are trademarks of David Mutascio and aren't covered by these licenses.
