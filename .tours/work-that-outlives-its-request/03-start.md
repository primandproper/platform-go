`Start` and `StartInTransaction` both land here. They differ in whose transaction this is, and in what happens after it: `Start` opens its own and enqueues when it commits, and `StartInTransaction` leaves the enqueue to its caller.

Above the highlight, the kind is looked up in the registry. So a process that only submits work still has to register the kinds it submits, even if it never runs a worker.

**The row comes back from the insert itself.** A read on another connection would find nothing, because the transaction may not have committed.

**A taken ID is not an error.** A caller that retries can pass `WithID` with an ID it derived from its own request. The insert is `ON CONFLICT DO NOTHING`, so the second attempt writes nothing, leaves the surrounding transaction usable, and returns the operation that already exists. That lookup runs on the reader, outside the transaction. If the existing row isn't visible there yet, the caller gets the lookup's own error, not found, and the comment explains why that is reported as it is.
