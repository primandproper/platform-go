`service` stops the worker by cancelling its context, then waits for `Run` to return for as long as its shutdown budget lasts (30 seconds by default, for the whole service).

From that moment:

1. **No new pass starts**, and this loop stops handing out the items it has already claimed, apart from one that was waiting for a slot. The rest keep their queue leases until they lapse, and each has spent an attempt.
2. **Running Runners see it directly.** They were given this context, so it is done for them too. The package doesn't treat that as a cancellation: an error a Runner returns because of it is classified like any other, which means it is retried if there is budget, and recorded as failed if this was the last attempt.
3. **The heartbeat stops.** The reporter's loop exits on the same context. The final flush still happens when the Runner returns, and it is detached, but between those two points nothing extends the lease.
4. **The outcome is written on `writeCtx`**, which ignores the cancellation and is still bound by [the deadline it was given at the start](docent:step/execute).

If the budget runs out first, the process exits with the row still `running`. That is the same as a crash: the lease lapses, and the queue or the sweep brings the operation back.

Where the pieces sit, for when you come back with a real problem:

- **Pending and never picked up:** is `Recover` scheduled, and does a worker run that registers the kind?
- **Running far too long, or run again and again:** compare how long the Runner takes with `WorkerConfig.Lease`, then look for "recording operation outcome" among the worker's errors.
- **Work done twice:** `operations_worker_leases_lost` counts the workers that noticed. One that finished first didn't.

Recording the operation safely is the easy half. The Runner is the half you write, and it has to be safe to run twice, including twice at once.
