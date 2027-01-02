An export, an erasure or a reindex takes longer than a request can wait. The handler accepts the work, returns an ID, and the client comes back to ask how it is going. `operations` is the package that makes that ID mean something after the process that minted it has gone.

The design is one row. State, progress, result and error all live on it, every status read is a read of it, and everything else in the package exists to move it forward:

1. A caller records the operation, then offers its ID to a work queue. Those are two commits.
2. A sweep re-offers any operation the second commit lost.
3. A worker claims the ID, takes a lease on the row, and runs the registered `Runner`.
4. While the Runner works, a reporter writes its progress. That same write extends the lease and picks up a cancellation.
5. The worker records an outcome: succeeded, failed, cancelled, or back to pending for another attempt.
6. A watcher reads the row and pushes what it finds to whoever is waiting.

The caller followed here is `dataprivacy`, whose exports and erasures are operations.

The steps to slow down on are the ones about the lease. By the end you should be able to say what happens when a worker stalls and a second one takes its row, which of the two gets to write, and what a run longer than one lease costs.
