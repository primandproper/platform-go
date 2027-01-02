```docent-timeline
title: A 60s lease, and one handler that takes three minutes
lanes:
  - { id: slow, label: "slow item" }
  - { id: quick, label: "quick item" }
  - { id: queued, label: "item waiting for a slot" }
unit: s
events:
  - { lane: slow, at: 0, label: "claimed, handler starts" }
  - { lane: quick, at: 0, label: "claimed, handler starts" }
  - { lane: queued, at: 0, label: "claimed, no slot yet" }
  - { lane: quick, at: 5, label: "done, leaves the heartbeat" }
  - { lane: slow, at: 20, label: "lease extended" }
  - { lane: slow, at: 40, label: "lease extended" }
  - { lane: quick, at: 60, label: "lease lapses: claimable" }
  - { lane: queued, at: 60, label: "lease lapses: claimable" }
  - { lane: slow, at: 180, label: "done, batch recorded" }
```

An item is in the heartbeat's set only while its own handler runs: `running.add` on the way in, `running.remove` on the way out. But the whole batch was leased at the same moment, and nothing is recorded until the whole batch is finished. That leaves two kinds of item holding a lease nobody is extending:

- **Finished, waiting for its batch-mates.** Its handler returned nil, and its `Complete` waits behind `wg.Wait()`. If a slower item keeps the batch open past the lease, another worker can claim it and run it again. This worker's `Complete` then matches nothing.
- **Claimed, waiting for a slot.** With the defaults, a batch of 20 runs 4 at a time. An item that waits longer than a lease can be claimed elsewhere, and this loop starts it anyway when a slot frees up, without checking.

So the heartbeat protects the slow item and not its neighbours. Both cases produce duplicates rather than wrong records, and they show up as `Reclaimed` on the second claim and in `items_fenced`.

Until that changes, size the lease for a whole batch, not for one missed tick: lower `Batch` toward `Concurrency`, or lengthen `Lease`, if your handlers vary a lot.
