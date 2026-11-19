The hand-written end of the path. `SQLStore.Load` contains no SQL: it calls `s.q.GetSubjectKey` with typed params and gets a typed row back.

`s.q` was built in `NewSQLStore`, a screen up:

```go
qd, err := shreddingdbDialect(d)
q, err := shreddingdb.New(qd, ddl.Qualify(s.prefix))
```

The dialect comes from `client.Dialect()`, so the store and its database cannot disagree, and `shreddingdbDialect` translates this module's dialect names to the generated enum. The comment there says what the construction amounts to: the prefix and the dialect are "the only two things the generated statements do not already carry. What executes is what sqlc analyzed, with one marker substitution."

What is left for hand-written code is everything sqlc has no opinion on:

- Which handle to run on. `s.client.Writer()` is deliberate here; the doc comment on `Load` explains that every caller is reacting to a write it just made, and a lagging replica would answer with the state before it.
- What an error means. `sql.ErrNoRows` becomes `ErrNoKey`, because a subject with no row is the normal state before anything is encrypted for them.
- Mapping the row to the domain type. `recordFrom`, at the bottom of this file, reads `row.WrappedKey`, `row.CreatedAt` and `row.ShreddedAt` into a `Record`.

That last function is the only place hand-written code names the generated fields, and so the only place a regenerated shape can break the build.
