## system2

dreaming, memory reconciliation, an knowledge graph building


### dreamer agent

The canonical agent instructions are [core/dreamer/instructions.md](core/dreamer/instructions.md).


### data

Default backend storage lives in [data/](data/): `episodes/`, `conversations/`,
and `wikis/`. Both MCP servers default there when launched from their respective
`mcp/` directories. Data location overrides remain available for other deployments.


### running

to test in codex, run this:

```sh
codex \
  -c 'mcp_servers.system2.url="http://127.0.0.1:8081/mcp"' \
  -c 'plugins."system1@mem-local".enabled=false' \
  'Read system/2/core/dreamer/instructions.md and act as that dreamer. Start with the available episodes.'
```
