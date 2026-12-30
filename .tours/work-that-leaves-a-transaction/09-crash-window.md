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

Suppose the process dies after `publisher.Publish` returned and before this function ran. Walk the row:

1. It is on the broker. In the table it has `published_at` NULL, `claimed_by` A, and a `claimed_until` up to `LeaseDuration` (30 seconds by default) in the future.
2. Nothing detects the death. The row simply becomes claimable again when its lease horizon passes. Until then, any later message with the same key waits behind it, because the ordering predicate only asks whether the earlier row is unpublished.
3. Another relay (or the same one, restarted) claims it under a new token, publishes it a second time, and marks it.

The consumer sees the message twice and the outbox records one delivery. Nothing is lost. There is no way to turn this into exactly-once from this side: the relay sets no deduplication key on the publisher, so a consumer that needs dedupe gets its key from the payload.

The `HeldBy` guard in the highlight handles the slower version of the same story, where A is not dead but stalled past its lease. B has taken the rows, and A comes back and tries to retire them. Addressed by id alone, A's write would mark B's rows published before B had published them. Addressed by id and token, it matches nothing: `retired` comes back short, the difference is counted as `outbox_messages_fenced`, and the rows stay with whoever holds them now.

The guard asks who holds the row, not whether the lease is fresh. If A overran its lease and nobody reclaimed, A's mark still lands. The work was done, and refusing the record would only mean doing it again.

A crash also costs the batch an attempt each, since `attempts` was incremented at claim.
