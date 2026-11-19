`Service` holds four slices, each stored in startup order. `Run` walks them forwards (profiler, every runner on its own goroutine, the pool group, then the servers) and this function walks them down. Adding a component at the right place in `New` is the whole of getting its shutdown right.

The order, and what each position buys:

1. `stopServers` drains ingress, all servers at once. They are independent and share one budget, so draining HTTP first would leave gRPC nothing but a hard stop.
2. Runners close in reverse start order. `resolveRunners` puts the outbox relay first up, so it is last down: it is the drain every other loop writes into, and it keeps polling while they write their last rows. This is why `Runner.Run` takes no context. A loop tied to the server's context would stop exactly when it still had work.
3. Flushes run forwards, after every producer has stopped: the metering flusher, the operations queue, the search index registry.
4. Closers release in reverse build order, so the database client, which anything above may have used on its way out, goes last.
5. The pillars shut down after the "shutdown complete" log line, so the shutdown is not the one invisible part of the process's life.

The `context.WithTimeout` at the top is `Config.ShutdownTimeout` applied once to the whole sequence. One budget rather than one per phase, because an orchestrator gives a process a single number. Phases compete for it, and later phases still run on an expired context: a `Close` that takes no context still releases its handle.

Errors are collected, not short-circuited. Every phase runs, and the caller gets everything that failed.

The injector's dependency graph could not produce this order. It does not know the relay has to outlive the HTTP server, which is the reason `Service` exists as a separate thing.
