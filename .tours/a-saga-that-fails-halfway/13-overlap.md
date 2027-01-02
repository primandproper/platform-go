```docent-sequence
title: A stale copy of the row
participants:
  - { id: a, label: "Worker A" }
  - { id: row, label: saga_instances }
  - { id: b, label: "Worker B" }
messages:
  - { from: a, to: row, label: "claim: cursor 0, then wait for a free slot", step: claim }
  - { from: b, to: row, label: "A's lease has lapsed: claim" }
  - { from: b, to: row, label: "lock, run steps 0 and 1, cursor 2, unlock" }
  - { from: a, to: a, label: "lock is free: drive from cursor 0" }
  - { from: a, to: row, label: "cursor 1: status is active, so it matches" }
```

This is the write behind every mid-pass advance, and its `WHERE` is the whole guard: this id, in an active status. It does not check the cursor, and it cannot check the holder, because the claim left no name.

So the predicate protects a finished saga. A late write against a `completed`, `compensated` or `stuck` row matches nothing, returns an error and counts a guard miss. It does not protect one still in flight.

**The lock is lost mid-pass.** Its TTL lapses, or its connection drops. Without refresh, nothing tells the running step. Another worker whose claim succeeds can take the lock, and both write, each overwriting the other. With `WithAutoRefresh` the pass's context is cancelled when the lock is lost, so its remaining writes fail.

**The lock works, but the row is old.** The diagram. A worker drives from the copy its claim returned and does not read the row again once it has the lock. If the lease lapsed first and another worker has been through, the cursor moves back and steps run a second time. If the other worker had started compensating, the stale write puts the instance back to `running`.

With an idempotency manager, the repeated steps replay their recorded results and the cursor catches up. Without one, they execute again. The manager does not help the case where the other worker had already undone a step: that `Do` still has a recorded success, so going forward replays it without redoing the work.

The other writes are no stricter. `Reschedule` has the same guard. `Release` matches on id alone, so it can clear a lease another worker has since taken. Compare [the outbox's version of this story](docent:tour/work-that-leaves-a-transaction.tour#crash-window), where a late report presents its claim token and matches nothing.
