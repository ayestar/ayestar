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

browse, search, and edit your wikis.


## what's in here

- `system/1` - fast memory mcp server (go)
- `system/2` - long term memory mcp server and the dreamer agent (go)
- `portal/` - wiki portal (node)
- `cli/` - `npx ayestar login`. logs a computer in so the plugins can save transcripts
- `.claude/` - claude code plugin
- `.codex/` - codex plugin

each folder has its own readme with more.


## transcript capture

the plugins can optionally save your conversation transcripts so memories can cite the original conversation.
it's off by default. likely secrets get removed on your computer before anything is sent. see [privacy.md](privacy.md).


## code and tests

most of the code is ai generated but heavily scrutinized and analyzed by me.
the unit tests are ai generated too.


## license

the server and portal are [AGPL-3.0](LICENSE).

the claude code plugin (`.claude/`), the codex plugin (`.codex/`), and the cli (`cli/`) are [Apache-2.0](cli/LICENSE). each of those folders has its own `LICENSE`.

contributing requires signing a [CLA](CONTRIBUTING.md).

"Ayestar" and the A* mark are trademarks of David Mutascio and aren't covered by these licenses.
