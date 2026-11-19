```docent-state
title: One outbox row
states: [pending, leased, published, quarantined]
transitions:
  - { from: pending, to: leased, on: claim }
  - { from: leased, to: published, on: "publish ok" }
  - { from: leased, to: pending, on: "publish failed" }
  - { from: leased, to: pending, on: "lease lapses" }
  - { from: leased, to: quarantined, on: "attempts spent" }
  - { from: quarantined, to: pending, on: Release }
run: [claim, "publish failed", claim, "attempts spent", Release, claim, "publish ok"]
```

When a publish returns an error, this one statement does three things to the row: pushes `next_attempt` out by exponential backoff, releases the lease now (so the retry is governed by the backoff and not by the lease), and stores the truncated error in `last_error`. It is guarded by the claim token for the same reason the mark is.

Once `attempts` reaches `Backoff.MaxAttempts`, the same write also stamps `quarantined_at`. A quarantined row is skipped by every future claim.

The package documentation is explicit about why that terminal state exists and what it trades:

- **Without it**, one permanently failing message blocks the head of the queue forever, which the documentation calls the failure this package is most likely to actually meet.
- **With it**, per-key ordering is what pays. A quarantined row stops blocking its key, so its successors publish without it: the key's stream resumes one message short. A consumer that chose a key because it cannot reorder has to treat `outbox_messages_quarantined` as a stop signal.

The way back is manual. `Relay.Quarantined` lists what was abandoned with the error that abandoned it, and `Relay.Release` makes ids claimable again. A released message keeps its attempt count, so it gets exactly one more publish and returns to the quarantine if that fails.

Quarantined rows are reaped on their own horizon, `QuarantineRetention`, a month by default against a day for published rows. Reaping one deletes an event nobody ever received, and the `Warn` line the reap writes is the last record that it existed.
