A Runner is handed a `Reporter`. `SetUnits`, `StartUnit`, `Advance` and the rest only touch a buffer under a mutex, so calling `Advance` in a tight loop costs an integer add.

This loop is what writes. It runs in its own goroutine for as long as the Runner does, and flushes on two signals:

- **The ticker**, every `ProgressInterval`, two seconds by default. Validation holds that to at most half the lease.
- **A wake**, sent at each unit boundary, so "3 of 9" is right when it becomes true. The channel holds one pending request, and boundaries that come faster than writes collapse into one.

It ticks unconditionally, and the comment explains why: the flush is also what extends the lease and polls for cancellation. So a Runner that reports nothing at all keeps its row too. What the heartbeat proves is that this process can still reach the database. It says nothing about whether the Runner is getting anywhere, which is why `dataprivacy` puts a timeout of its own around the work.

Nothing on `Reporter` returns an error, and the Runner never waits for a write. That second part matters on SQLite: a Runner inside a transaction holds the only writer, and a flush it waited on would be waiting on it.
