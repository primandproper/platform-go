```docent-sequence
title: A stalls, B takes over, A comes back
participants:
  - { id: a, label: "Worker A" }
  - { id: db, label: work_queue_items }
  - { id: b, label: "Worker B" }
messages:
  - { from: a, to: db, label: "claim: name A, attempts 1", step: claim }
  - { from: a, to: a, label: "stalls, no heartbeat" }
  - { from: b, to: db, label: "claim after the lapse: name B, attempts 2" }
  - { from: a, to: db, label: "complete (key, A): matches nothing" }
  - { from: b, to: db, label: "complete (key, B): retired" }
```

This is the statement the name exists for. It addresses each item by key and name together, so A's late report looks for a row that says A, and the row says B.

Without the second half of that pair, the failure is worse than a duplicate. A's `Complete` would retire the item while B is still working on it. If B then failed, its `Release` would skip the row as already completed, and the item would be recorded done with the work never finished.

Look at what the predicate doesn't test: `lease_until`. If A stalled but nobody took the item, the row still says A, and A's completion lands.

`Complete` returns no error when rows don't match. An item somebody else holds, one an operator removed and one that never existed all call for the same response from a worker, which is none. The shortfall goes to the `items_fenced` counter and a log line. A steady rate there means leases are shorter than the work.
