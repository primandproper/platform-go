```docent-sequence
title: A crash between publish and mark
participants:
  - { id: a, label: "Relay A" }
  - { id: broker, label: Broker }
  - { id: db, label: outbox_messages }
  - { id: b, label: "Relay B" }
messages:
  - { from: a, to: db, label: "claim: lease 30s, token A, attempts 1", step: claim }
  - { from: a, to: broker, label: "publish (succeeds)", step: publish }
  - { from: a, to: db, label: "mark published: never sent, A is gone" }
  - { from: b, to: db, label: "claim after the lease lapses: token B, attempts 2" }
  - { from: b, to: broker, label: "publish again (the duplicate)" }
  - { from: b, to: db, label: "mark published, held by B" }
```

Suppose the process dies after the loop published its messages and before the highlighted call ran. Walk one row:

1. It is on the broker. In the table it has `published_at` NULL, `claimed_by` A, and a `claimed_until` up to `LeaseDuration` (30 seconds by default) in the future.
2. Nothing detects the death. The row becomes claimable again when its lease horizon passes. Until then, any later message with the same key waits behind it, because the ordering predicate only asks whether the earlier row is still undelivered.
3. Another relay (or the same one, restarted) claims it under a new token, publishes it a second time, and marks it.

The consumer sees the message twice and the outbox records one delivery. Nothing is lost.

The window is as wide as the batch. Messages are published one at a time and marked together at the end, so a crash on the last of them republishes every message before it. A batch also spends an attempt per row when this happens, because `attempts` was incremented at the claim.

The same thing follows if the process survives and only the mark fails, which is what the comment here describes.

There is no way to turn this into exactly-once from this side. The relay sets no deduplication key on the publisher, so a consumer that needs to dedupe gets its key from the payload.
