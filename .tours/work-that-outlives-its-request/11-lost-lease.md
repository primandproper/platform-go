`Held` is false when the row has left `running`: somebody finished it, or released it back to pending. Two things follow.

- **The Runner is told to stop**, on the channel it already watches for cancellation. The comment's argument is that both mean the same thing to it: stop, this isn't yours now.
- **`lost` is set.** When the Runner returns, the worker checks it before looking at the result. If it is set, the outcome is abandoned: the queue item is completed, `operations_worker_leases_lost` goes up by one, and the row isn't touched.

The last flush is what makes that check current. When the Runner returns, `close` stops the loop and writes the buffer one final time, and only then does the worker ask about the lease. `close` also marks the reporter closed under the write lock, so a flush that was already queued up can't land after the operation has been released and claimed by someone else.

So this path covers a row that has moved to another state. The next step is the case where it hasn't.
