This is the leaf constructor, and it returns `*SQLStore`, not `Store`. The caller chose SQL, so it gets the concrete type and whatever only that type offers (`TablePrefix`, `Digest`). The `var _ Store = (*SQLStore)(nil)` a few lines above keeps conformance a compile-time fact.

The `database.Client` is read for its dialect and then dropped. The store keeps no connection of its own: every write is handed a `Tx` and every read an executor, so there is nothing for it to run a statement on by itself. That is what makes a nil executor an error (`ErrNilExecutor`) and not a fallback.

What the constructor does build, once:

- The generated querier, from the two facts the generated statements do not carry: the dialect and the table prefix.
- The observer, from whatever logger and tracer provider the options left behind. Nil is a valid input and means noop.
- One counter, for signups by status.

One gap is stated in the doc comment and worth knowing: the prefix has to match the one the migrations were rendered with, and nothing here can check it. A mismatch shows up as a missing table on the first query.
