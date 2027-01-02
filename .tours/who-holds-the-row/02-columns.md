The highlighted columns are the lease. They answer different questions, and the rest of the tour depends on keeping them apart:

- **`lease_until` says when the row is up for grabs.** It is the only thing a claim looks at. "Never leased" and "lease lapsed" are the same state to a claimer, so the column is NOT NULL and starts at the epoch, which keeps the claim predicate to one comparison.
- **`leased_by` says whose row it is.** It is the only thing a report looks at. It is nullable on purpose: NULL matches nothing, so an unheld row answers to no name, not even the empty string a hand-built `Item` would carry.

A lapsed lease changes neither column. Nothing runs when time passes. The row keeps A's name until somebody else's claim overwrites it, which turns out to matter twice later on.

There is no payload column. An item is a key, and the worker looks up what it means.

The primary key, `(queue_name, item_key)`, is also the order every writer takes its row locks in. More on that near the end.
