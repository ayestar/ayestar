## system1

fast memory storage and recall

Episodes are saved to `data/episodes/episodes.jsonl`. Conversations are saved to
`data/conversations/<conversation_id>.jsonl`, with ordered user/assistant messages
and structured tool calls/results. These paths are relative to the MCP server's
working directory. Override them with `SYSTEM1_EPISODE_DIR` and
`SYSTEM1_CONVERSATION_DIR`.

The Codex plugin sends new transcript items to `POST /capture` while a session is
running. It runs asynchronously and links recorded `remember` results to their
conversation, filling in `conversation_id` and `captured_after` on each episode. `captured_after` is the ID of the last dialogue
item at capture time, not a claim that this one item is the episode's sole source.
The model still supplies only `content`.

Existing episodes are left without conversation references. No wiki processing
or queue consumption happens here.
