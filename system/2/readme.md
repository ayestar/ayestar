## system2

dreaming, memory reconciliation, an knowledge graph building


### dreamer agent

The canonical agent instructions are [core/dreamer/instructions.md](core/dreamer/instructions.md).


### data

there are a few data backends availible

- postgres with pgvector when `DATABASE_URL` is set ([core/store/postgres](core/store/postgres))
- JSONL files under `-data-dir` otherwise ([core/store/jsonl](core/store/jsonl)):
  `episodes/`, `conversations/`, `wikis/`, and `dreamer-events/`


### running
`docker compose up` from the repo root starts Postgres and both servers.

you can also just run each server yourself with `go run .`

to test in codex, run this:

```sh
codex \
  -c 'mcp_servers.system2.url="http://127.0.0.1:8081/mcp"' \
  -c 'plugins."ayestar@mem-local".enabled=false' \
  'Read system/2/core/dreamer/instructions.md and act as that dreamer. Start with the available episodes.'
```
