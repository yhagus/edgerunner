---
status: accepted
---

# One runner ceiling, with Test Runs of an agent sharing their turn's slot

Chat Thread turns, queued Test Runs and Test Runs that an agent starts count toward one ceiling, coordinated in Redis, and wait in one line in the order in which users asked for them. A turn keeps its runner while its agent waits for a Test Run, which needs a runner of its own, so with a ceiling of 1, or with every slot held by such turns, waiting for a free slot would never end. A Test Run of an agent therefore takes a free slot if there is one, and otherwise shares the slot of its turn, one Test Run at a time. No turn ever waits for another one to end. The price is that the ceiling bounds the runners at work, not the containers: there can be up to twice as many, half of them idle in a tool call.

## Considered Options

- **Refuse the Test Run when no slot is free**: keeps the number of containers strict, but the agent could never test its work at a ceiling of 1 and would fail at random on a busy server.
- **Reserve two slots for every turn**: no turn could run at a ceiling of 1, and most turns would waste the second slot.
- **Pause the container of the turn**: frees CPU but not memory, and Claude Code could lose its connection to the endpoint.
