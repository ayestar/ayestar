## system2 mcp(s)

internal mcp(s) used by dreamer agents to perform their respective tasks

```sh
cd system/2/mcp
go run .
```

[Wiki authoring guide](../core/wiki/guide.md)
^important

### Pending episode tools

`list_pending_episodes` returns available references oldest first. Use
`read_episodes` for their content and source context; historical retrieval
continues to include claimed and completed episodes.

1. `claim_episodes({"ids": [...]})` reserves a selected set atomically and returns
   `claim_id`, `episode_ids`, and `expires_at`.
2. Investigate and save the necessary wiki changes. Use `renew_episode_claim`
   with `{"claim_id": "...", "ids": [...]}` when more time is needed.
3. `complete_episodes` takes that same input to finish accounted-for episodes.
   Use `release_episodes` with that input for deferred work.

Each operation can target the full selection or a subset. The server supplies
the owner and lifetime; the model does not generate ownership IDs or timestamps.
Claims last ten minutes by default; `-claim-lifetime 20m` changes that duration.
A lost claim must be acquired again before continuing its reconciliation.
Claims coordinate episodes; they do not lock wiki pages.

Pending state uses `episodes/pending.json`, shared with System1's current local
backend. The existing pending backend handles recovery and claim expiry. These
MCP tools do not add scheduling or automatic dreamer startup.
