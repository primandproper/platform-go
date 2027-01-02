```docent-sequence
title: Where a crash repeats the effect
participants:
  - { id: worker, label: Worker }
  - { id: idem, label: "Idempotency store" }
  - { id: ext, label: "Third party" }
  - { id: row, label: saga_instances }
messages:
  - { from: worker, to: idem, label: "claim the step's key" }
  - { from: worker, to: ext, label: "Do: the charge lands" }
  - { from: worker, to: idem, label: "record the result (crash before this: charged again)" }
  - { from: worker, to: row, label: "move the cursor (crash before this: replayed)", step: persist }
```

`run` decodes the persisted state, calls your `Do` or `Undo` under `StepTimeout`, contains a panic, and returns the new state. What varies is whether an idempotency `Manager` wraps it.

**Without one, every resumption re-executes the step.** The manager is optional and `sagacfg.RegisterWorker` builds a worker without it if none is registered. Nothing warns you.

**With one**, the step runs under a key made of the instance, the phase and the step name. The attempt number is left out on purpose, so the attempt after a crash finds the record of the one before it. Only successes are recorded, so a step that returned an error runs again under the same key.

What is left open:

- **Between the effect and the record.** A crash there repeats the effect. Nothing that doesn't share a transaction with the third party can close this. Pass the instance ID into the provider's own idempotency key if the step costs money.
- **A record that could not be written.** The manager logs and counts the failure but returns success, because the work did happen. The repeat is then possible until the cursor moves.
- **A key still in flight.** A second attempt that finds the first one's claim gets `ErrInFlight`, which the worker treats as a failed step like any other: it spends an attempt.
- **Time.** Completed records expire, after 24 hours by default.
