Each flush is this one statement:

- **It records progress.** The two counters go through `GREATEST`, so they never move backwards. A second attempt's reporter is seeded from the row for the same reason: starting from zero, its writes would all be discarded until it caught up. The unit name and message are plain overwrites.
- **It extends the lease**, to a full `Lease` from the database's now.
- **It answers a question.** `cancel_requested` comes back in the same round trip, so nothing has to poll for it separately.

Every write also raises `revision`, which is how [the watcher](docent:step/watcher) knows something changed.

The predicate is the row's ID and `state = running`. If it matches nothing, the store returns `Held: false` without an error, and the reporter treats that as a lost lease.

There is no test that the lease is still live, and for a worker that is merely late that is a kindness: if its lease lapsed and nobody took the row, the next flush picks it back up. What the predicate also lacks is any test of whose lease it is.
