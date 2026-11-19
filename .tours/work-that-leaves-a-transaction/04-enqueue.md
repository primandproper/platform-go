The parameter type is the design. `database.Tx` is produced only by `Client.WithTransaction`, and the `Writer` holds no database handle of its own, so there is no way to enqueue outside a transaction by accident. The package documentation is blunt that this used to be advice and is now a fact about the types.

Two things happen before the row is written:

- **Side effects run first**, on the same `q`. A `SideEffect` registered at construction derives further messages from the ones the caller passed (the search index event is the worked example), so an event every write owes is not something each call site has to remember. An error from one aborts the enqueue, and the caller's transaction rolls back with it.
- **`write` inserts one row per message.** It is one `INSERT` per message and not a multi-row statement because the SQL is a committed corpus that sqlc checks against the schema, and a statement whose text depends on its argument count cannot be in one. The round trips happen inside a transaction that is already open.

`write` also reads the clock once for the whole call, so every row from one `Enqueue` shares a `created_at`. That detail comes back in the ordering step.

The payload is marshaled to JSON here and stored as bytes. The relay republishes those bytes untouched, so the broker receives what a direct `Publish` of the same value would have sent, and adopting the outbox needs no consumer change.

If a notify channel is configured, `write` ends by sending a payload-free `pg_notify` on the caller's `q`. The next step is about who is listening.
