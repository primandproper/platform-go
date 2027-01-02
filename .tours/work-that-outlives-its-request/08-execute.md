**When `Begin` refuses**, this worker completes the queue item and leaves. The comment's reasoning is that whoever owns the operation has an item of their own.

There is one item per operation, though, because the queue is keyed by ID. When a long run's queue lease lapses and a second worker is refused here, the item it completes is the only one. The first worker's own `Complete` or `Release` will then match nothing. If that first worker dies, or wants a retry, what brings the operation back is [Recover](docent:step/recover), and it comes back with its attempt count at zero.

**`writeCtx` is detached from shutdown**, so a deploy that arrives mid-run can still record what happened.

It also carries a deadline of one `Lease`, and the clock on that starts here, before the Runner does. The same context is passed on to `Finish`, to `Release` and to the queue writes at the end. Progress flushes aren't affected, because each one makes a fresh deadline for itself. So for a Runner that works for longer than one lease:

1. Its flushes keep landing, and the row's lease keeps moving forward.
2. It returns a result.
3. `Finish` is called with a context that has already expired, and fails. The worker notes the error and moves on, and still counts the outcome in its metrics.
4. The row stays `running` until its lease lapses, and then `Recover` offers it again.

With the default configuration that line is two minutes. Nothing records the outcome of a run that crosses it, and because the attempt count starts over, `MaxAttempts` doesn't end the cycle. A Runner that notices its work is already done and returns quickly does finish on the next pass. `dataprivacy`'s does: it checks whether the request was already fulfilled before it does anything.
