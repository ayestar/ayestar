# Wiki portal

With System2 running, start the portal from the repo root.

```sh
npm --prefix portal install
npm --prefix portal start
```

Open [the wiki library](http://127.0.0.1:8082). Enter a title in the filter or
press `/` to focus it. The reader renders wiki links, section links, citations,
and backlinks.

The portal reads current wikis through System2 at `http://127.0.0.1:8081/mcp`.
Set `SYSTEM2_MCP_URL` for another endpoint or `PORTAL_HOST` and `PORTAL_PORT`
to change the listener.
