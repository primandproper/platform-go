`Runner` is the loop most consumers should use, and one pass of it is the lifecycle of a batch: claim, start the heartbeat, run the handlers, stop the heartbeat, write the outcomes.

Two contexts here are detached from the runner's, and both are about shutdown:

- **The heartbeat's**, so a handler that is still finishing keeps its item while it does.
- **The outcome writes'**, so work that finished during a shutdown is recorded. Otherwise every deploy would leave its in-flight items to be run again.

`writeCtx` lasts a whole lease, which means these writes can land after the lease has lapsed. They still count if nobody else has claimed the item, because the fence asks for the name and not the time. Refusing a late report from a worker nobody replaced would only get the work done twice.

Notice the order, though. `record` runs once, after `work` has returned, and `work` returns when the slowest handler does. Hold on to that for two steps.
