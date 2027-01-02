A pass claims up to `Batch` items (four by default) and runs them `Concurrency` at a time (two by default).

The claim leases the **key**, for `Lease`, which is two minutes by default. This worker never extends it. Any operation that runs longer than that will have its queue item lapse while the work is still going, and another worker will claim the same key.

That is planned for. The comment says it: the row's guarded `Begin` decides who runs an operation, and a queue lease that lapses early costs a wasted claim.

The **row** has a lease of its own, `claimed_until`, and that is the one that gets extended.

Two details in the loop:

- **Waiting for a slot uses up the queue lease.** With four claimed and two running, the last two sit with their leases counting down. If one lapses and somebody else begins it first, this worker's late attempt is refused at `Begin`.
- **Claiming is what counts an attempt.** `item.Attempts` was incremented by the claim, before anything ran. An item that is claimed and never started has still spent one.
