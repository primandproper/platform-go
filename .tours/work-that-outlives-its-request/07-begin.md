This is the gate. The `WHERE` clause asks two things:

- **Is the operation still active?** Pending and running both count. Running has to, because that is the state a dead worker leaves behind.
- **Has the lease run out?** `claimed_until` is `NOT NULL` and starts at the epoch, so a fresh row passes without a special case for NULL.

Two workers holding the same ID can both send this. The first to commit pushes `claimed_until` into the future, and the second finds that its predicate no longer holds and gets no row. Both instants come from the database's clock, so the workers' clocks don't have to agree.

MySQL and SQLite have no `RETURNING` here, so the same update runs in a transaction that reads the row back only if the update's count says it matched.

Nothing detects that a worker has died. Its lease passes, and the next `Begin` succeeds. It is the same recovery [the outbox relay](docent:tour/work-that-leaves-a-transaction.tour#claim) uses.

Now look at what the statement doesn't write. It sets `state`, `attempts`, a lease and a new `revision`. It records no name for the worker that won. The outbox's claim stamps one. Keep that in mind for [the step on fencing](docent:step/no-holder).
