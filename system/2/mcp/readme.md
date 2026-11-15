## system2 mcp(s)

internal mcp(s) used by dreamer agents to perform their respective tasks

```sh
cd system/2/mcp
go run .
```

The listener defaults to `0.0.0.0:8081`, including the Tailscale interface.
Clients use `http://127.0.0.1:8081/mcp` locally or the server's Tailscale address.
For another data location or listen address, use `-data-dir` / `-addr`, or
`SYSTEM2_DATA_DIR` / `SYSTEM2_ADDR`. Startup logs show absolute storage paths.
The default data directory is `system/2/data` (`../data` from this server
directory), shared with System1: `episodes/`, `conversations/`, and `wikis/`.
That directory belongs to the backend machine.
