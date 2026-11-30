# dreamer

dreamers are the agents that read from the episode queue, adding them to longterm memory, as well as performing ongoing maintainence on the wikis.
the dreamers are the individual agents spun up. right now, they use the same internal mcp, system/2/mcp. this gives them the tools needed to perform their work.
however, even though there is one canoical "dreamer", there are 2 mode they run under, wiki-maintainer and memory-reconciler. even though both of these modes use the same mcp and recieve the same mcp instructions,
theyre spun up using different prompts.


## supervisor

the supervisor is the always-running process that checks the episode queue and triggers the dreamers. if the queue has work to be processed, it will spin up a memory reconciler. 
it will also spin up a wiki-maintainer at a set interval. maybe this dreamer will move to always on, but for the sake of cost, it is currently explicitly triggered by the supervisor at a set interval.
im interested in giving the dreamer a sleep() tool so it can go to sleep itself when there is nothing to do, effectively moving the lifetime management from the supervisor to the dreamer itself.
the dreamers can run uner any harness as theyre simply triggered using a cli process execution with an injected prompt. right now, im using opencode. seems to be working fine and allows for model agnosticism.
