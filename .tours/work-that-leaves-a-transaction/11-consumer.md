Everything upstream promised at-least-once and per-key order up to the publish call. So the consumer's contract is: tolerate a duplicate, and do not assume order you did not arrange for with the broker.

`searchsync` is the in-module consumer that shows how to make both free. Its side effect is registered on the writer with a table of rules. For an event type a rule names (a deployment that indexes comments would name the comment event from earlier), the side effect derives an index event in the same transaction, the relay publishes it to that index's topic, and it arrives here.

The index event carries a document ID and an operation. It does not carry the document. `apply` reads the row back through the `Fetcher` and indexes whatever it finds:

- **Redelivery converges.** Applying the same event twice indexes the row's current state twice.
- **Out-of-order delivery converges.** Whichever event is applied last, it indexes the current row, not the body that was current when the event was written.
- **A row that has since vanished is a delete**, not an error. The source is what the index converges toward.

The cost is one source read per event, and the `searchsync` documentation says that read is what the correctness rests on. The `Target` interface completes it: `Upsert` is last-write-wins by ID and `Delete` of an absent document is not an error, which is what lets the pipeline run without a deduplication key.

A consumer that cannot be made convergent this way (it sends an email, it charges a card) needs a key to dedupe on. The data-change envelope from the emit step carries one: the `ID` minted before the enqueue, identical on every redelivery because the relay republishes the stored bytes.
