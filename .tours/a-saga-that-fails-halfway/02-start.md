`start` is reached from `StartInTransaction` with the caller's `Tx`, or from `Start`, which opens one of its own. Either way it makes two writes on that `q`: the instance row, and the `started` event.

Prefer `StartInTransaction`. A saga started in its own transaction after the caller's has committed does not exist if the process dies in between, and whatever the caller wrote to decide to start it has already happened. It is the same argument as [enqueueing an outbox message](docent:tour/work-that-leaves-a-transaction.tour#enqueue).

Two fields matter later:

- **`StepNames`** is a copy of the definition's step list as this build knows it. The worker compares it with its own before every pass.
- **The second argument to `Save`** is when the row first becomes claimable. A first-step `Delay` is a timestamp on the row, not a sleep, so it survives a restart and occupies no worker.

`Save` only inserts. An upsert would let a retried start rewind a saga that was already moving.

Nothing else happens in the caller's transaction. A `Worker` finds the row on its poll tick.
