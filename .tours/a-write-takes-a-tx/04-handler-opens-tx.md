The store will not open a transaction, so somebody above it must. The README's phrase is "a caller with nothing to join", and an RPC handler is that caller: nothing above it holds a transaction it could be handed.

`s.client` is a `database.Client`. `WithTransaction` begins on the write pool, runs the closure, commits on a nil return and rolls back on an error or a panic. The closure receives a `database.Tx` and nothing else: no handle to commit or roll back with, so returning an error is the only way to abort.

`NewServer` takes the client for exactly two things, and says so: `Reader()` for the read RPCs, and this call for the writes.

There is one way in, and its alternatives were rejected by name on `Client.WithTransaction` in primitives-go:

- no `database.Atomic(ctx, client, fn)` free function, because it would be this method with its receiver moved into an argument;
- no per-store `WithTransaction` wrapper (`operations` and `saga` each had one and lost it);
- the package-level `database.WithTransaction(ctx, client, fn, opts...)` exists only to carry options such as `RetryOnConflict`, which the method cannot take without breaking every implementer.

Note what the closure passes down: `tx` and `req.scope`, in that order, straight into the store.
