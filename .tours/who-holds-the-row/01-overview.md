Every background loop in this module works the same way: a row says work is owed, a worker takes the row for a while, does the work, and reports back. "For a while" is the dangerous part. Nobody can tell a dead worker from a slow one, so the row goes back on offer when its time is up, and sometimes the first worker is still going.

This tour follows that story through `workqueue`, where the lease is the whole product:

1. An item is enqueued, and worker A claims it under a lease.
2. A heartbeat keeps the lease alive while A works, for the items it covers.
3. A stalls. Its lease lapses, and worker B claims the same item.
4. A comes back and tries to report. What it writes has to match nothing.

Two promises are easy to confuse, and only one of them is made:

- **The work may run twice.** Always possible, in every package here. Your handler has to tolerate it.
- **The record is never wrong.** An item isn't marked done by a worker that no longer holds it.

The last step compares the other leases in the module, because they don't all keep the second promise the same way.
