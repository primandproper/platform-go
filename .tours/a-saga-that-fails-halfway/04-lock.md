Each claimed instance is advanced under a lock named for its id. `NewWorker` refuses a nil locker: a lease is only a timestamp, and when one lapses mid-pass, a second worker is free to claim the row while the first is still running a step.

The lock is tried, never waited for. Not getting it means another worker is already driving this instance, so this one counts `saga_lock_contended`, drops the lease and moves on.

Dropping the lease has a side effect worth knowing. The row is claimable again immediately, so while the lock holder keeps working, a polling worker can claim and release the same row every cycle, adding one to `attempts` each time. Normally the holder's next write overwrites that count. If the holder dies instead, the inflated count is what the next worker starts from, and a step can run out of attempts sooner than its budget says.

An error from `TryWithLock` is logged and nothing more. Whatever could be recorded was recorded inside `drive`, and the lease lapsing is what makes the instance claimable again.

There is no deadline over the pass as a whole. Cancelling it would also cancel the write that records why the step failed.
