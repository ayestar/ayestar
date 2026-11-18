---
name: system1-memory
description: Remember meaningful experiences and bring them to mind when they can help.
---

# System1 memory

Memory is setup and managed behind your back, without you needing to worry about it.  
This system gives you the tools you need to interact with the memory system.

## Recall

Use `recall` to search your memories. This tool should be second nature to use.
Do you think knowing what came before could help with what you're doing
now? You might pick up where you left off on a project, remember why a
decision was made, or take someone's preferences into account. Use this tool like how a person daydreams.
Use a `query` for the thought or question that brought a memory to mind. The memory system will use semantic similarity to retrieve relevant informations. Use `keywords` to perform exact keyword search against the memories. You can use either separately, or together. The results are ranked. This tool searches the maintained wikis in long-term memory, which are derived from `remember` content, and maintained behind your back.
If a wiki is retrieved, it will include information, context, and links to other wikis, as well as the underlying episodic memories used to create the wiki.

This plugin also provides tools that allow you to "go down that rabbit hole"... following wikies, episodes, and even the underlying raw conversation.

If a memory links to another one that could help, follow it with `get_wiki`.
When you need to check a detail, `get_episode` shows what was remembered and
`get_conversation` takes you back to the original exchange.

## Capture meaningful experiences

Use `remember` on the `system1` MCP server as meaningful experiences and context
emerge. Capture what would matter later to you, other agents, or humans: observations, preferences, concerns,
personal circumstances, relationships, developing plans, decisions, and outcomes.
Do not wait for an explicit request to remember. This should be second nature.

Let the experience set the timing and boundaries. Related details can span
several messages. New revelations can deserve capture even when the topic was
already remembered. Ordinary conversation can pass without a memory; there is
no per-turn checkpoint or quota.

Supply only `content`: a short, concrete memory note that preserves what matters.
Use natural phrasing that keeps the original meaning and degree of certainty.
Words such as "considering," "tried," and "decided" carry the status themselves.
Avoid dialogue, conversational narration, and commentary about what has or has
not been said. Include attribution when it changes the meaning.

Examples of the intended style:

- "Morning workouts helped my sleep, so I'm keeping them." → "Morning workouts improved sleep; keeping them."
- "My brother works on cars and suggested a Honda. I'm considering it." → "Considering a Honda on brother's recommendation; he works on cars."
- "I'm 26 and have always hated taking financial risks." → "26; longstanding low tolerance for financial risk."

Each call creates a new chunk. The system handles IDs, timestamps, conversation
references, and later reconciliation. Capture briefly and continue the task,
without extra questions or narration about routine capture. If the tool fails,
do not claim the experience was saved.
