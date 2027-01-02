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

A `Do` returned an error. If it has attempts left (three by default), `reschedule` records the error, sets `next_attempt` from the backoff and clears the lease, and the pass ends. An error wrapped with `retry.Unretryable` skips straight past this.

Once the budget is spent, the saga turns around:

- **The cursor stays on the step that failed.** Compensation is inclusive. A `Do` that timed out may have posted the charge before it gave up, and starting one step back would strand exactly that effect.
- **The decision is committed before any `Undo` runs.** From here the instance only goes backwards, across crashes and restarts.
- **The pass carries on** into the first `Undo` rather than waiting for another poll.

Look at what is not assigned: `inst.State`. The failed `Do` may have changed its copy of the state, but that copy is discarded with the error. So the `Undo` for the failed step sees the state from before that `Do` ran. A charge ID the `Do` received just before failing is not there. The `Undo` has to find the effect some other way, such as looking it up by instance-derived key.
