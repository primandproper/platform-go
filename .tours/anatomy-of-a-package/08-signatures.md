One write and one read, side by side. The first three parameters of each are the pattern every store in this module repeats.

`tx database.Tx` on the write: a `Tx` can only be produced by `Client.WithTransaction`, so the signature proves the caller is already inside one. The row, its audit entry and its outbox event can then commit as one fact.

`q database.SQLQueryExecutor` on the read: the wider type. A `Tx` satisfies it, so the same read serves a caller on `Client.Reader()` and a caller mid-transaction who needs to see its own uncommitted write.

`scope tenancy.Scope` on both: an opaque type, not a string, so a call that names no tenant does not compile. There is no unscoped variant of any method. A single-tenant deployment passes `tenancy.Global()` everywhere.

That is all this tour says about either rule. The point for the anatomy is that you can read which kind of method you are looking at from its second parameter.

The full account of both rules, and what holds them, is [A write takes a Tx](docent:tour/a-write-takes-a-tx.tour#overview).
