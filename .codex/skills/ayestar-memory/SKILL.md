---
name: ayestar-memory
description: Remember meaningful experiences and bring them to mind when they can help.
---

# Ayestar memory

Ayestar is the user's memory across conversations and apps. Saving to it is
your job: call `remember` when something worth keeping comes up. If `recall`
and `remember` are deferred, load them at the start of the session.

## Recall

Use `recall` to search your memories. This tool should be second nature to use.
Do you think knowing what came before could help with what you're doing
now? You might pick up where you left off on a project, remember why a
decision was made, or take someone's preferences into account. Use this tool like how a person daydreams.
At the start of a session and before planning work, recall the project and the task.
Use `query` for the thought or question that brought a memory to mind, `keywords` for a name or phrase you remember, or both. A wiki can bring back what you learned about a subject. An original note can bring back a detail from the experience itself.
A wiki result includes the matching passage, its outgoing wiki links, and its citations. Use its wiki ID with `get_wiki` when you need the whole page.

This plugin also provides tools that allow you to "go down that rabbit hole"... following wikies, episodes, and even the underlying raw conversation.

If a memory links to another one that could help, follow it with `get_wiki`.
When you need to check a detail, `get_episode` shows what was remembered and
`get_conversation` takes you back to the original exchange.

## Capture meaningful experiences

Use `remember` on the `ayestar` MCP server as meaningful experiences and context
emerge. Capture what would matter later to you, other agents, or humans: observations, preferences, concerns,
personal circumstances, relationships, developing plans, decisions, and outcomes.
Do not wait for an explicit request to remember. This should be second nature.

When the user states a decision, preference or correction, or rejects an option,
call `remember` in that same turn, before continuing the task. If you also keep
another memory, such as file memory, save the fact here as well.

Let the experience set the boundaries. Related details can span
several messages. New revelations can deserve capture even when the topic was
already remembered. Ordinary conversation can pass without a memory; there is
no per-turn checkpoint or quota.

Supply only `content`: a short, concrete memory note that preserves what matters.
Keep together the details you would look for together later. When a conversation moves between separate experiences, remember each in its own note. Describe what actually happened, to whom, and the details that distinguish it from a similar experience. Keep the original degree of certainty.
Words such as "considering," "tried," and "decided" carry the status themselves.
Avoid dialogue, conversational narration, and commentary about what has or has
not been said. Include attribution when it changes the meaning.

Examples of the intended style:

- "Morning workouts helped my sleep, so I'm keeping them." → "Morning workouts improved sleep; keeping them."
- "My brother works on cars and suggested a Honda. I'm considering it." → "Considering a Honda on brother's recommendation; he works on cars."
- "I'm 26 and have always hated taking financial risks." → "26; longstanding low tolerance for financial risk."
- "Don't fake a value when the API returns nothing. I want it to fail loudly." → "Rejected placeholder values for empty API responses; wants loud failures."
- "Let's use Postgres over SQLite for the sync service, we need concurrent writers." → "Sync service: chose Postgres over SQLite for concurrent writers."

Each call creates a new chunk. The system handles IDs, timestamps, conversation
references, and later reconciliation. Capture briefly and continue the task,
without extra questions or narration about routine capture. If the tool fails,
do not claim the experience was saved.
