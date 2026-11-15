## wikis

Stored wiki pages live in [../../data/wikis/](../../data/wikis/).

a maintained, evidence-backed account of a recognizable subject.
subject can be anything: person, project, practice, ongoing situation, concept, etc.
its purpose is to give a future reader as much uderstanding as possible to optimally reason about the subject without re-deriving an understanding using first-principles/memory episodes.


### structure

| element | contribution |
|---|---|
| stable id | underlying id used for tracking and ref |
| title | recognizable name of the subject | 
| lead | summary of page | 
| section(s) | dynamic sections within the wiki | 
| references | episodes used to create the wiki, ref'ed inline | 
| backlinks | wikis that link to this one |


### constructing

core question when asking to generate new wiki: would someone reasonably want to retrieve this as a standalone pubject, indepenently? is there enough supporting episodes to support that understanding?


### rules

- each wiki id is unique
- each wiki has a lead "section", which is simply a summary of the page outside any defined section, at the top of the page
- leads are mandatory
- sections are not necessarily required, but should be used for structure
- section lables must be unique to each wiki
- for now, no nesting sections. only top level sections are honored
