Everything so far keeps the row honest. None of it makes a handler run once. These are the ways it runs twice, or runs when it should not:

| Cause | What the next `Due` shows |
| --- | --- |
| the worker was slow or died, and the lease lapsed | `Reclaimed` true, `Attempts` above 1 |
| the handler did the work and then returned an error | `Attempts` above 1 |
| the timer was moved while it was firing | nothing: attempt 1, not reclaimed |
| the key was scheduled again after it fired | nothing: attempt 1, not reclaimed |
| the timer was cancelled while it was firing | there is no next `Due` |

The middle rows are why the flags are diagnostics and not a way to deduplicate. What a handler owes instead:

1. **Read the subject first.** Is the trial still there, and is it really over? This covers the move, the cancel and the redelivery, none of which the package can stop once the handler has started.
2. **Make the effect conditional on that state**, ideally in one transaction: expire the trial where it is still active. A second run then finds nothing to do.
3. **Carry a stable key into anything external.** Build it from the subject and its deadline as the domain records them. `Due.RunAt` will not do, because a release changes it.
4. **If the effect is an event, [enqueue it in that same transaction](docent:tour/work-that-leaves-a-transaction.tour#enqueue).** The state change and the message then commit together, and a repeat produces neither.

The context is the worker's and is cancelled at shutdown. A handler that returns early because of that is released with the retry delay, like any other failure.

Exactly once here means that one claim's report retires the row. Once for the customer is the handler's job.
