The queue is `workqueue`, and its enqueue can't join anybody's transaction: it merges every in-flight call on the process into one upsert and commits that on its own.

So there is a moment when the operation is recorded, readable, pending, and queued nowhere. A process that dies in that moment leaves it there.

The order is deliberate. Enqueue first and a worker can claim an ID whose row isn't visible yet. It would be refused, and it would retire the queue item on its way out, which loses the dispatch just as thoroughly.

Returning the error would be worse than logging it. By this point the row has committed. Telling the caller that the start failed invites a retry, and without `WithID` a retry is a second operation doing the same work.

What makes logging acceptable is that something else is looking for exactly this row.

If you would rather have the message live or die with your row, that is what [the outbox](docent:tour/work-that-leaves-a-transaction.tour#enqueue) is for.
