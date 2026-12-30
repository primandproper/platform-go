```docent-state
title: A saga instance
states: [running, compensating, compensated, completed, stuck]
transitions:
  - { from: running, to: completed, on: "last Do succeeds" }
  - { from: running, to: compensating, on: "a Do exhausts its attempts" }
  - { from: running, to: stuck, on: "definition drift" }
  - { from: compensating, to: compensated, on: "every Undo succeeds" }
  - { from: compensating, to: stuck, on: "an Undo exhausts its attempts" }
  - { from: stuck, to: compensating, on: "Resume (was compensating)" }
  - { from: stuck, to: running, on: "Resume (was running)" }
run: ["a Do exhausts its attempts", "an Undo exhausts its attempts", "Resume (was compensating)", "every Undo succeeds"]
```

The worker's loop has the relay's skeleton: poll, claim a batch under a lease (attempts incremented at claim, for the same crash-loop reason), work, record. Two things are added on top, because here the work is somebody's `Do` and not a publish:

- **A per-instance distributed lock** as well as the lease. `NewWorker` refuses a nil locker: a lease is a timestamp, and a lease that lapses mid-pass is exactly when two workers would run the same step.
- **A cursor.** Each pass runs as many steps as fit in `AdvanceTimeout` and persists after every one, so a step that runs after a crash sees exactly the state that was saved.

This function is what the outbox has no equivalent of. When a `Do` fails, it is rescheduled with backoff, like a failed publish. When it has used its budget, the outbox would quarantine. A saga turns around:

- **Status becomes `compensating` and the cursor stays on the failed step.** Compensation is inclusive, and the comment says why: a `Do` that returned an error may still have posted the charge before it failed. So `Undo` must be a no-op when there is nothing to undo.
- **The pass carries straight on** into the first `Undo` (`return true`), walking the cursor back to zero. Step delays are not honoured on the way back.

Compensation can fail too, and that is `stuck`: the saga's quarantine. The budgets are deliberately lopsided (the documentation gives ten compensation attempts against three forward ones) because giving up on a `Do` costs a compensation and giving up on an `Undo` costs a person. Nothing resolves `stuck` automatically. The alert is on the `saga_instances_stuck_depth` gauge, a level that survives a deploy, and `Runner.Resume` puts the instance back into the phase it left.

On duplicates: a step can run twice (crash after the effect, before the cursor is saved). With an idempotency `Manager` configured, each step runs under a key of instance, phase and step, without the attempt number, so a replay after a crash returns the recorded result. Without one, every step re-executes on resumption. Either way the window between "the effect landed at the third party" and "the record committed" stays open, and the documentation tells a billable step to carry the instance ID into the provider's own idempotency.
