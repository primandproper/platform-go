The write runs on `tx`, which is the caller's. `Schedule` opens no transaction of its own and refuses a nil one, so the trial and the timer that ends it are one commit.

Both directions matter, and one is worse. A timer left behind by a rolled-back trial fires for a subject that does not exist, and a handler can notice that. A trial that commits without its timer never ends, and nothing anywhere reports an error.

`notify` is on the same `tx`. When `Config.NotifyChannel` is set, Postgres holds the notification until commit and drops it on rollback, so a worker is never woken for a row it cannot see.

What the caller takes on is the retry. A deadlock aborts the transaction it happens in, and only the transaction's owner can open another one. So `Schedule` returns the error, where the set's own writes (claim, complete, release, reap) retry up to `WriteAttempts` times. `database.RetryOnConflict` on the caller's transaction is the way to re-run the whole thing.

Rows were sorted by key just above. Every writer here that waits for a lock takes its locks in key order, which is what keeps two overlapping batches from deadlocking each other.

Why the parameter is a `database.Tx` and nothing wider is [another tour's subject](docent:tour/a-write-takes-a-tx.tour#tx-marker).
