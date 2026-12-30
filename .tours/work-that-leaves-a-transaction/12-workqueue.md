`workqueue` is the other queue in this module, and its `Enqueue` is deliberately the opposite of the outbox's: it cannot take your `Tx`.

The reason is in the highlighted comment and it is structural. Every in-flight `Enqueue` on a process is merged into one upsert (the group commit the package documentation credits with ending a production deadlock), so the write belongs to the process and commits on the batcher's connection at a moment no caller chose. A batch shared between callers cannot be handed to one caller's transaction.

So the two differ in what they are for:

| | `outbox` | `workqueue` |
| --- | --- | --- |
| Stores | a payload for a topic | a key and nothing else |
| Joins your Tx | always | never |
| Who does the work | whoever consumes the topic | your own handler, under a lease it must keep extending |
| Finished means | the row is marked published | `Complete` under the claim's name |

A key enqueued inside `WithTransaction` survives that transaction's rollback, and a worker can claim it before the row it names is visible. An enqueue made after commit can fail and leave a row nobody is coming for. The comment gives the two ways to close that, and the module uses both:

- **Enqueue after commit, plus a sweep.** `operations` does this. `dataprivacy` calls `StartInTransaction` inside its write, enqueues after the commit, and logs a failed enqueue instead of returning it, because `operations.Recover` re-offers any operation that was recorded and never queued.
- **Write the intent into the transaction and let a consumer enqueue.** That is an outbox message whose consumer calls `EnqueueKeys`, which is the edge on the map. The package's `ExampleQueue_Enqueue_outbox` is this shape.

Either way the handler owes two things: idempotence (two workers can briefly hold one key when a slow worker's lease lapses) and tolerance for a key whose subject does not exist.

What `workqueue` shares with the relay is the fencing idea from the crash step: a claim stamps a name, and `Complete`, `Release` and `Extend` address an item by key and name together, so a straggler's late report matches nothing.
