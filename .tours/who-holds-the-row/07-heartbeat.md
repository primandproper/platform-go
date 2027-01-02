Every `ExtendInterval`, one statement pushes out the leases on the items being handled. The interval defaults to a third of the lease, and validation rejects anything over half, so at least one missed tick is survivable.

This is what lets a lease be short while the work is long. Without it, the lease has to outlast the slowest item you will ever run, and a dead worker's items stay parked for just as long.

Two things the heartbeat does not do:

- **It doesn't stop a handler that has lost its item.** When the extension matches fewer rows than it named, `leases_lost` goes up and the handler carries on. Somebody else is already running the item, and cancelling this copy wouldn't undo that.
- **It doesn't shorten a lease.** The SQL takes the greater of the current horizon and the new one.

A failed extension is logged and nothing more. The next tick tries again, and if none gets through, the lease lapses like any other.

What it extends is `running.snapshot()`. The next step is about what is in that set.
