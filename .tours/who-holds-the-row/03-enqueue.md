Enqueueing a key that is already in the table merges into the existing row. While the item is unfinished, a second enqueue can only make it more urgent: priority takes the greater value, `available_at` the earlier one. Attempts, the original enqueue time and the last error stay put.

If the row is already completed, every `CASE` takes its other branch and the item starts over.

**The case to watch is an enqueue that lands while a worker holds the item.** It is unfinished, so the enqueue merges: nothing about the row records that somebody asked again. When the worker then completes the item, that second request is complete too, even if the worker had read its subject before the change that prompted it.

So a key means "this needs doing", not "this changed again". If your enqueue signals a change, the worker can miss the latest one. Closing that gap is up to you: compare versions before finishing, for example, or sweep for subjects that changed after they were last processed.

The write also commits on its own, outside any transaction of yours. `Enqueue`'s doc comment covers what that costs.
