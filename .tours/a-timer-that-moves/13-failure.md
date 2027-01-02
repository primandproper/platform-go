```docent-state
title: One timer row
states: [scheduled, leased, fired, stalled]
transitions:
  - { from: scheduled, to: leased, on: claim }
  - { from: leased, to: fired, on: complete }
  - { from: leased, to: scheduled, on: release }
  - { from: leased, to: scheduled, on: "lease lapses" }
  - { from: leased, to: scheduled, on: "moved mid-firing" }
  - { from: leased, to: stalled, on: "fails on its last attempt" }
  - { from: stalled, to: scheduled, on: "schedule again" }
  - { from: fired, to: scheduled, on: "schedule again" }
run: [claim, release, claim, "fails on its last attempt", "schedule again", claim, complete]
```

A handler that returns an error or panics has its firing released: the lease is dropped, the truncated error is stored, and the timer is pushed out by `RetryDelay` (a minute by default, flat). Both fences apply, so a straggler cannot push back a timer another worker is holding.

The delay is written to `run_at` itself. There is no separate retry column, so the instant the caller asked for is gone from the row after the first failure, and `Late` on the retry is measured from the retry time.

`attempts` is not reset by a release. Once it reaches `MaxAttempts`, 20 by default, no claim returns the row again. That is stalled, and it is quiet:

- The row stays in the table with its last error. It is never reaped, because the reaper only removes fired rows.
- `OldestDueLateness`, the number the package says to alert on, covers claimable timers only. A stalled one is not in it. Watch `Stats.Stalled` as well.
- Nothing resolves it on its own. Scheduling the key again does, because a schedule resets the attempts.

A worker that dies on the last attempt gets there too, with no error recorded for that attempt. The outbox calls the same idea [quarantine](docent:tour/work-that-leaves-a-transaction.tour#poison) and gives it an explicit list and release.
