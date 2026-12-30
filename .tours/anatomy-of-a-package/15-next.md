The shape, in the order you walked it:

1. `config/do.go` registers the store; `config/config.go` turns a `Config` and options into a call to the leaf constructor.
2. `NewSQLStore` returns a concrete type that keeps no connection, with every optional dependency defaulting to a noop.
3. `Store` states the rules: a `Tx` for writes, an executor for reads, a `tenancy.Scope` on everything.
4. A write validates, runs generated statements on the caller's `Tx`, and calls its hook on that same `Tx`.
5. The statements are generated and checked against the DDL in `migrations/`, which the consumer installs at a version of its own choosing.
6. `mock/` is generated from the same interfaces.

To test the model, open `issuereports` or `comments` and find each part. The core files carry the same names.

Then look at the packages that bend the shape, because each says why in its `doc.go`: `sessions` (its records may not be in SQL at all, so it takes no `Tx`), `shredding` (its keys table may live in a different database), and `workqueue` (`Enqueue` batches its callers' writes into a commit of its own).

What this tour skipped inside `waitlists`: the `grpc`, `mcp` and `privacy` subpackages, `recording.go`, and the error mappers. Each is a surface over the store you have just read.
