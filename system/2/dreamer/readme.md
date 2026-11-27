# Dreamer supervisor

With System2 running, start the supervisor from this directory with `go run .`.
Set `SYSTEM2_MCP_URL` to use a different server. The default is
`http://127.0.0.1:8081/mcp`.

The supervisor emits one JSON object per trigger on stdout. Diagnostics go to
stderr. This version observes the queue and emits events only.

| Dreamer | Emit when | Default |
| --- | --- | --- |
| Episode reconciliation | Available count reaches `-episode-count` **or** the oldest available episode reaches `-episode-age` | 5 episodes or 30 minutes |
| Wiki maintenance | `-wiki-interval` elapses since startup or the last maintenance event | 24 hours |

Check immediately at startup and every `-poll` (default 1 minute). Evaluate
both rules on each successful System2 check. A failed check is retried on the
next poll. If both rules fire, stdout gets two independent lines.

Episode triggers report the current available queue depth in `pending_episodes`.
With defaults, four available episodes trigger on the first successful poll at or
after the oldest recording reaches 30 minutes. Each qualifying poll emits another
event. If both episode thresholds match, the reason is `episode_count`. Active episode claims are excluded by System2.
Restarting the supervisor starts a new wiki maintenance interval.
