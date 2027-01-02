`Stranded` reads two kinds of row: pending ones created longer ago than `RecoverAfter` (a minute by default), and running ones whose lease lapsed at least that long ago. `Recover` offers all of them to the queue again.

It doesn't try to establish that an operation is really lost. The comment says why it couldn't: the row and the queue are two tables, and no read spans both consistently. So an operation that is merely waiting its turn in a long backlog matches too, and is counted as stranded. Offering it again is safe, because the enqueue merges on the key and [the guarded claim](docent:step/begin) decides who runs it.

Merging isn't quite free, though. Three effects are worth knowing:

- **An item that is still queued becomes due now.** The upsert keeps the earlier of the two due times and the sweep asks for no delay. An operation waiting out `RetryDelay` is pending, and if it was created over a minute ago the sweep cuts that wait short.
- **An item that was already completed starts again at zero attempts.** The attempt count lives on the queue item, and reviving a completed item resets it.
- **The start's priority and delay don't come along.** They were never on the operation row.

`operationscfg.NewJobs` renders this as a job that runs every minute, and a service built from a `service.Config` schedules it without being asked. A deployment that assembles its own scheduler and leaves this out has no answer to the previous step.
