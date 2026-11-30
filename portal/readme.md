# Wiki portal

With System2 running, start the portal from the repo root.

```sh
npm --prefix portal install
npm --prefix portal start
```

Open [the wiki library](http://127.0.0.1:8082). Enter a title in the filter or
press `/` to focus it. Click a numbered citation or an episode reference to
read the archived episode and see its metadata.

The portal reads wikis and their cited episodes through System2 at `http://127.0.0.1:8081/mcp`.
Set `SYSTEM2_MCP_URL` for another endpoint or `PORTAL_HOST` and `PORTAL_PORT`
to change the listener.

Each page shows its creation time, last edit, and source count. Older wikis
use their file modification time for the last edit and show an unrecorded
creation time. New saves persist timestamps with the page. Wiki, activity, and episode times
use the viewer’s browser timezone. Server-rendered times use UTC until JavaScript runs.

Open [Dreamer activity](http://127.0.0.1:8082/activity) for the latest 100
supervisor events, newest first. Finished runs include the harness-reported
USD cost, model, session ID, duration and report when available.
