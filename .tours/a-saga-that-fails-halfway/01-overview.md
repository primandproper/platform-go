A saga is for an effect that is several steps, each against something that cannot join a transaction, where the fourth failing means the first three have to be taken back. Charge a card, reserve stock, notify a partner: no commit spans them, so the package keeps a cursor in a row and a worker that moves it forward or back.

This tour follows one instance that goes wrong:

1. It is started inside the caller's transaction, claimed, locked, and checked against the code that will run it.
2. A step runs, and its result is committed to the row.
3. A `Do` runs out of attempts. The cursor turns around.
4. An `Undo` runs out of attempts too. The instance is `stuck`, and a person brings it back.
5. Two workers hold the same instance. This is the part that needs care, because the lease has no name on it.
6. Shutdown, and which rows are ever deleted.

Three separate things stand between a saga and a duplicate charge, and each covers something the others do not:

| | Stops | Does not stop |
| --- | --- | --- |
| The lease (`claimed_until`) | a second worker claiming the row | a worker that already has the row from carrying on after the lease lapses |
| The distributed lock | two workers driving one instance at once | a worker driving from a copy of the row read before it got the lock |
| The idempotency key | a recorded step running again | a repeat in the gap between the effect and the record |

By the end you should be able to say which of the three a given failure gets past, and what your `Do` and `Undo` have to tolerate because of it.
