`database.Tx` is declared in primitives-go, so this step shows the nearest place platform-go touches its mechanism. The declaration itself, at the pinned version (v2.17.1), is:

```go
Tx interface {
	SQLQueryExecutor

	// isTx marks an executor as a transaction. It exists to be unimplementable
	// outside this package, and has no behavior.
	isTx()
}
```

`isTx` is the whole mechanism. No type outside the `database` package can declare that method, and inside the package the only thing that builds a `Tx` in production is `RunInTransaction`, the engine under every client's `WithTransaction`. A parameter typed `Tx` is therefore a claim the compiler checks, where a `SQLQueryExecutor` parameter made the same claim in prose and accepted `Client.Writer()` without complaint. Embedding the executor is also what lets a `Tx` be passed to any read.

The highlighted type shows the marker at work. `txcount.Tx` is a test helper that counts statements, and it has to *embed* a `database.Tx` to be one: the promoted `isTx` is the only way to acquire the method. `Wrap` takes an existing `Tx`, so in its intended use there is always a real transaction underneath.

The same lines show the limit. Embedding satisfies the interface whatever value is embedded, so the type system stops a `Tx` being implemented from scratch, not being wrapped.

primitives-go's doc comment on `Tx` lists what else the type does not catch:

- **Escape.** A callback can stash its `Tx`. It is marked spent the moment the callback returns, before commit or rollback, so later use fails with `ErrTransactionClosed` at runtime.
- **Lifetime.** A goroutine that outlives the callback gets the same error, and its write is lost.
- **Nesting.** `WithTransaction` inside a callback opens a second, independent transaction, not a savepoint.
- Holding a `Tx` does not stop the same code from also calling `Client.Writer()`, whose statements commit on their own.
