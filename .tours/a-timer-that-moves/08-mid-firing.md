```docent-sequence
title: The trial is extended while its expiry is running
participants:
  - { id: worker, label: Worker }
  - { id: db, label: scheduled_timers }
  - { id: app, label: "Request handler" }
messages:
  - { from: worker, to: db, label: "claim: instant T1, name A", step: claim }
  - { from: app, to: db, label: "schedule the same key at T2", step: move }
  - { from: db, to: app, label: "lease and name revoked" }
  - { from: worker, to: db, label: "complete (key, T1, A): matches nothing", step: complete }
  - { from: worker, to: db, label: "claim at T2, name B" }
```

This test is the title of the tour. A worker holds the firing under an hour's lease. The trial is extended. The worker finishes and reports what it was handed.

Without the fence that report would set `fired_at` on the new schedule, and the extended trial would never end. With it, the report matches nothing: `Fired` is 0, `Outstanding` is 1, and the last lines claim the timer again on its new instant without waiting for the old lease.

**What the fence does not do is stop the handler.** It was already running, and nothing reaches into a goroutine. The row is right, but the expiry may have run on a trial that was just extended. If that matters, the handler has to check its subject before acting: read the trial and see whether it is really over.

The next claim will not flag this. Moving the timer reset its lease to the epoch and its attempts to zero, so the new firing arrives as attempt 1 with `Reclaimed` false, whatever the old handler managed to do.
