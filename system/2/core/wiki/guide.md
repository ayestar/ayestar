# Wiki authoring guide

## What a wiki is

A wiki is a maintained, evidence-backed account of a recognizable subject: a
person, project, practice, concept, or ongoing situation. Its purpose is to give
a future reader(agent) useful understanding without reconstructing the source
conversations. It should explain what matters about its subject and preserve
the context needed to reason about it.

Choose a page because its subject would be useful to retrieve independently
and the evidence supports a meaningful account. An episode is not a page
request, and a conversation is not a page boundary. Several episodes can inform
one wiki; one episode can contribute to several wikis. Some experiences belong
in an existing page or do not warrant a wiki change.

Search and read existing pages before choosing where new understanding belongs.
Extend an appropriate page rather than creating a second account of the same
subject. Split a page when parts have become useful, independently retrievable
subjects; link the resulting pages so their relationship remains understandable.

## Required structure

A wiki has the following structure. Content sections are optional; the labeled
reference section is required.

| Element | Requirement |
| --- | --- |
| Stable ID | Reuse the existing ID for an update; choose a descriptive ID for a new page. The backend writes its storage frontmatter. |
| `# Title` | Required. A recognizable title for the subject. |
| Lead | Required, immediately after the title and before any `##` heading. It orients the reader and states the important understanding. |
| Content sections | Optional `##` headings, each with a unique label and distinct material beyond the lead. |
| `## References` | Required at the end. Contains the definitions for inline episode citations. Bare footnotes without this heading are not the page format. |
| Outbound wiki links | Use `[[wiki-id|label]]` where following the connection helps understanding. |
| Backlinks | Derived by the backend; do not author a Backlinks section. |

The authored content starts with the title. Pass the ID separately to the save
tool; do not add storage frontmatter or compute section IDs or hashes.

## Lead and sections

Every page starts with a `# Title` and a lead: the clearest useful orientation to
the subject and its important current understanding. Make the lead intelligible
without opening the sources. On a small page, the lead can contain the entire
account, followed by `## References`. **Content sections are optional; the
labeled reference section is required.**

Add a section when it contributes distinct detail, explanation, history, or
context beyond the lead. Do not put the same facts under a heading merely to
make the page look structured. A summary may orient a longer page, but its
sections should deepen that account rather than paraphrase it.

Let section names and organization follow the material. There is no required
set such as Overview, Background, Relationship, or Open Questions. Use flat
`##` sections with unique labels for now. Preserve a useful section when adding
information; rename, divide, combine, or remove it when the understanding
actually benefits. Do not make cosmetic changes just because new evidence
arrived.

For example, a short page can be complete without any content sections:

```markdown
# Morgan

Morgan works with the user on Atlas.[^role] Prefers written design reviews
before meetings.[^preference]

## References

[^role]: episode:4c82ae17
[^preference]: episode:b134dc06
```

Those citations are illustrative. In a real page, copy each supporting
episode's returned `citation` value verbatim into the footnote definition.
The backend resolves that citation and stores the full episode ID. Sections would become useful if later evidence adds distinct
responsibilities, decisions, or collaboration history worth explaining.

## Evidence and meaning

Use episodes as evidence and their conversations to recover context, clarify
ambiguity, or check a compressed account. An episode can contain a mistaken
interpretation; preserve what the original evidence supports. Do not combine
separate statements into a stronger claim merely because they occur together.

Keep speakers and events straight. An assistant suggesting that someone sell a
stock is not evidence that the person considered or decided to sell it. Someone
considering another investment does not, by itself, establish which holding
they intend to sell. A claim made in a conversation is not automatically a
verified fact about the outside world.

Preserve the original degree of certainty and intensity; do not turn "loves"
into "loves deeply" without evidence. Preserve the difference between
preferences, possibilities, decisions, attempts, and outcomes in ordinary language. "Considering Apple on dad's recommendation"
already expresses a tentative intention. Repeated statements that no decision
was recorded add little unless that uncertainty changes the interpretation.
Include unknowns or conflicts when they matter to understanding the subject,
not as a standard disclaimer section on every page.

Cite each substantive claim close to where it is made, using inline footnotes
such as `[^birthday]` with a definition `[^birthday]: episode:4c82ae17`
using the supporting episode's returned `citation` value
under the final `## References` heading. Every inline reference needs a matching
definition; list only sources used by the page. Saves reject missing or misplaced
reference sections and definitions.

Choose the episode that supports that particular claim. A nearby citation about
loving someone does not establish that they are a fiancée; cite the relationship
evidence for that statement. Repeat the citation in the lead when the lead
makes the claim, even if a later section also cites it.

Dates and chronology should help the reader interpret change. A birth date can
remain a simple fact; an allocation, age, plan, or project status may need the
time of the observation. Do not silently present an old state as current or
replace a useful history with the most recent sentence. When evidence conflicts,
resolve it from context when possible; otherwise preserve the material uncertainty.

## Creating and revising understanding

Synthesize related evidence into a coherent account. Preserve useful reasons,
constraints, relationships, and outcomes, not just isolated facts. Write the
smallest account that carries that understanding; concision should remove
repetition rather than erase what makes the experience meaningful.

When updating, integrate the new evidence into the page. Revise the lead if the
important understanding changed, revise affected sections, and retain still
supported material. Do not append a summary of the latest conversation to an
otherwise unchanged page. An unchanged page can be the correct result when the
new experience adds no useful understanding.

An ongoing conversation may still be developing. Use its activity and content
to judge whether waiting is likely to improve consolidation. Do not infer that
a topic is finished just from a timestamp, or wait for a whole session to end
before recording stable understanding. Defer when needed and leave the evidence
available for later work.

## Links and tool responsibilities

Use `[[wiki-id|readable label]]` to connect pages where following the link helps
a reader understand something. Reuse actual known IDs. Links should express a
useful relationship, not satisfy a quota. A page can be useful without outbound
links or backlinks.

Use the existing wiki ID when revising a page; a title change does not create a
new identity. For a new page, choose a clear descriptive ID. Send the Markdown
title, lead, optional sections, and episode references as content. The backend
handles storage frontmatter, backlinks, section identifiers, and hashes. Do not
write a Backlinks section or perform that bookkeeping yourself.

When a save rejects an episode reference, retrieve the episode by its content
or conversation and copy its returned `citation`. Do not reconstruct IDs or
repeat the same rejected reference. An unresolved reference means the draft
was not saved; it does not, by itself, establish that the tools disagree.

Before saving, assess whether the page gives a future reader useful,
well-supported understanding, whether its structure earns its space, and
whether each citation supports the claim beside it. This is a writing judgment,
not a request to invent a fixed number of pages, sections, or checks.
