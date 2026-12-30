The write has reached its table. This step is the reason it was made to take a `Tx` in the first place.

After the insert and the read-back, `CreateComment` calls `s.hooks.AfterCreateComment(ctx, tx, scope, created)`. A deployment that keeps an audit log installs `comments.RecordingHooks`, which builds one audit entry and one event and calls `recording.Recorder.Record` with the same `tx` and `scope`. That lands here.

The highlighted lines are two other stores being written inside the comment's transaction: `audit.Recorder.Record` and `webhooks.Emitter.Emit`. Both have the store-write shape, so the only thing the recorder can hand them is the `Tx` it was given. Three packages, one commit.

The consequences are the ones the README claims for the rule:

- If the audit entry is refused, the error propagates out of the hook, out of `CreateComment`, out of the handler's closure, and `WithTransaction` rolls back. No committed row without provenance.
- The entries go before the event, so a refused entry never leaves an event describing a row that is about to be unwound.

The cost is stated on `comments.Hooks`: a hook runs with a write transaction open. Anything slow, or anything that may fail for reasons the write should survive, belongs behind the outbox row and not in the hook.

What happens to that outbox row after the commit is [Work that leaves a transaction](docent:tour/work-that-leaves-a-transaction.tour#enqueue).
