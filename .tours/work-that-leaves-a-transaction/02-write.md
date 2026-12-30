`CreateComment` never opens a transaction. It is handed a `database.Tx`, writes the row, reads it back, and then passes the same `tx` to `AfterCreateComment`.

That last call is where the side effect is decided. With `comments.RecordingHooks` installed, the hook calls `recording.Recorder.Record`, which writes the audit entries first and then calls `webhooks.Emitter.Emit`, all on this `tx`. The recorder's comment gives the reason for the order: a refused audit entry must never leave an event in the outbox describing a row that is about to be unwound.

A hook error fails the write. That is the point of running it here and not after commit: the row, its audit entry and its event are one fact, and they commit or roll back as one.

Nothing has left the database yet. The next step is where the event becomes something that can.
