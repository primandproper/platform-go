`pass` is the whole loop body: claim a batch, run the handlers, record the outcomes. Two decisions here are about what happens when it is interrupted.

**The writes run on a detached context.** `context.WithoutCancel` means a shutdown in the middle of a batch still records what was done. On the worker's own context, every clean deploy would leave finished firings unrecorded and have them run again.

**They get a full lease of extra time**, so they can land after the lease they were taken under has expired. This is why the fence asks for a name and not a live lease. A liveness check would refuse this write, and if nobody else took the firing, that only means doing finished work twice. The test named "a lapsed lease nobody else took still completes" pins it.

Two consequences of the shape:

- **Nothing is recorded until the whole batch is done.** `fire` waits for every handler before it returns. A process killed on the last of twenty leaves the nineteen that succeeded unrecorded, and they all come back. The outbox has [the same window](docent:tour/work-that-leaves-a-transaction.tour#crash-window) between its effect and its record.
- **On shutdown, timers that had not started yet are in neither list.** They are not released. They wait out the lease, and the claim has already counted an attempt against them.

A failed `Complete` is logged and not returned, for the same reason: the lease lapses and the firing repeats, which is a duplicate and not a loss.
