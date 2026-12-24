---
status: accepted
---

# Live previews travel through the runner connection and Redis

The connection to a runner belongs to the worker that started it, while viewers arrive at any API process, possibly on another host. The RFB stream of each viewer therefore takes the ways that exist already: a gRPC stream over the runner's attached standard streams to the worker, a pair of short, bounded queues in Redis to the API, and a WebSocket to the browser. No runner gets a reachable port, no worker has to be addressable, and nothing new needs authentication or configuration. Every viewer has a connection of its own with flow control from end to end, so a slow one waits alone, and the API decides message by message whose input goes on. The price is that all pictures pass through Redis, which must have the bandwidth for it.

This replaces the `websockify` hop that ADR-0003 implies. It only turns TCP into WebSocket, and would have needed a port on the runner that the API can reach.

## Considered Options

- **The API connects to `websockify` in the runner**: needs a network path from every API process to every runner, which ADR-0001 closes on purpose, and `websockify` knows no users.
- **The worker listens and the API connects to it**: fewer hops, but every worker needs an address, a port, TLS and authentication between processes, which self-hosted setups would have to configure.
- **One shared stream per run, fanned out over Redis Pub/Sub**: cheaper with many viewers, but RFB is stateful for each viewer, so the platform would have to decode the screen and encode it again, and Pub/Sub drops data for whoever is slow.
