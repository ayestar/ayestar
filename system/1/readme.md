## system1

fast memory storage and recall

The default backend data directory is `system/2/data`, shared with System2.
Episodes live in `episodes/episodes.jsonl`; conversations live in
`conversations/<conversation_id>.jsonl`; wiki pages live in `wikis/`.

Start from this server's directory:

```sh
cd system/1/mcp
go run .
```

Override the data root with `-data-dir` or `SYSTEM1_DATA_DIR`. Existing
`SYSTEM1_EPISODE_DIR` and `SYSTEM1_CONVERSATION_DIR` overrides still work.
Defaults are relative to the server's working directory shown above.
The listener defaults to `0.0.0.0:8080`; override it with `-addr` or
`SYSTEM1_ADDR`. Startup logs show absolute storage paths.

The Codex plugin sends new transcript items to `POST /capture` while a session is
running. It runs asynchronously and links recorded `remember` results to their
conversation, filling in `conversation_id` and `captured_after` on each episode. `captured_after` is the ID of the last dialogue
item at capture time, not a claim that this one item is the episode's sole source.
The model still supplies only `content`.

Existing episodes are left without conversation references. No wiki processing
or queue consumption happens here.
