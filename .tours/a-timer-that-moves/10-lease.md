```docent-sequence
title: A worker overruns its lease
participants:
  - { id: a, label: "Worker A" }
  - { id: db, label: scheduled_timers }
  - { id: b, label: "Worker B" }
messages:
  - { from: a, to: db, label: "claim: instant T, name A" }
  - { from: a, to: a, label: "handler still running, lease lapses" }
  - { from: b, to: db, label: "claim: instant T, name B, reclaimed" }
  - { from: a, to: db, label: "complete (key, T, A): matches nothing" }
  - { from: b, to: db, label: "complete (key, T, B): fired" }
```

There is no heartbeat. Nothing extends a lease while a handler runs, and there is no method to do it with. A worker that dies stops reporting, its lease lapses, and the next claim takes over. Nothing has to detect the death.

The price is that a slow worker looks the same as a dead one. In the sequence above both handlers run. The name keeps the record honest: A's report cannot retire a firing B is still working on, which matters because B may be about to fail and release it. It does not undo the duplicate.

That makes this the one setting to do arithmetic on. The lease covers the whole batch, not one handler. With the defaults (20 timers, 4 at a time, a one-minute lease) a batch is five rounds, so handlers averaging more than about 12 seconds put its tail past the lease. Validation cannot catch that, because it does not know how long a handler takes.

Lower `Batch`, raise `Concurrency` or lengthen `Lease`. A longer lease has its own cost, since it is also how long a dead worker's timers wait.
