# Tracks v4

**Design, 2026-12-14.** Build a headless Tracks Core and a terminal client
alongside v3 in this repository. The first proof is one interactive agent
that keeps working through a client disconnect and a Core restart, without
tmux. Workflows and remote clients build on that foundation.

| Read | For |
|---|---|
| [Vision](VISION.md) | What a person working with Tracks should experience |
| [Concepts](CONCEPTS.md) | What belongs to a Station, a task, a run or a session |
| [Decisions](DECISIONS.md) | What we've agreed, the alternatives and the trade-offs |
| [Architecture](ARCHITECTURE.md) | What runs where, what survives a failure and what crosses the API |
| [Roadmap](ROADMAP.md) | First PRs, the alpha acceptance test and the path to a release |

**Decided** is a constraint on the design. **Proposed** is a way to meet
it. **Open** needs a decision; **deferred** is outside the current scope.
Mark work **implemented** only when it ships, with a link to the change.
Record changes of direction in the decision log, including what they
supersede. A milestone here is not a list of features available today.

## Starting from v3

The [current roadmap](../ROADMAP.md) remains separate. In particular:

- [Trains](../design/trains.md) and the [software factory](../design/factory.md)
  describe delegation, questions, decisions, CI and handoff. Side Tracks
  can already discover and start plugin Trains on their own relay.
- The [agent protocol](../design/protocol.md) describes plugin manifests,
  live agents and message envelopes. The v4 workflow design must account
  for these contracts; it doesn't assume every proposal there shipped.
- [Backends and repo config](../design/backends.md) covers services and
  configuration trust. The [review](../design/review.md) and
  [sandbox](../design/sandbox.md) notes capture constraints to check
  before porting those features.
