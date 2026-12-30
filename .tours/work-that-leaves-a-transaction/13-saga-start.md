An outbox message is one effect. A saga is for the case where the effect is four or five steps, each against something that cannot join a transaction, and the third failing means the first two have to be taken back.

It starts with the move this tour opened on. `start` is reached from `StartInTransaction` with the caller's `Tx` (or from `Start`, which opens one of its own), and it does two writes on that `q`:

- **`store.Save` inserts the instance row**: the definition name, the JSON state, the cursor at step 0, status `running`. The second argument is when the row first becomes claimable, which is how a first-step delay is honoured without a sleep anywhere.
- **`publish` hands the `started` event to the `EventPublisher`** on the same `q`.

The package documentation says to reach for `StartInTransaction` where you can, for the reason the outbox exists: a saga started in its own transaction after the caller's has committed does not exist if the process dies in between, and whatever the caller wrote to decide to start it has already happened.

Note what `rec.StepNames` is for. The step list is copied onto the row at start, and the worker compares it with the registered definition before every pass. Definitions are code and versioning is out of scope, so an instance whose stored step names no longer match is marked `stuck` for a person to look at. It never runs a compensation against a list it did not start with.

From here nothing else happens in the caller's transaction. A `Worker` picks the row up on its poll tick.
