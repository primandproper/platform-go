`Render` is where the dialect enters. `querygen.For(d)` returns a generator for one dialect, the three builders run against it, and `RenderFile` joins the results into one file's worth of sqlc input.

The builders do not branch on dialect themselves. For `GetSubjectKey` the three renderings come out identical; for `InsertSubjectKey` they do not (`ON CONFLICT ... DO NOTHING` on Postgres, a modifier on the other two), and that difference lives inside querygen, not here.

`Render` is called from two places, and the pairing is the design:

- `shredding/internal/queriesgen` writes its output to disk.
- `queries_test.go` compares its output to what is on disk (and asserts properties of the text).

So the function is both the generator and the definition of "current". The `RegisterTable` call is a side effect unrelated to this path: it feeds a registry consumers read back to truncate tables between integration tests.
