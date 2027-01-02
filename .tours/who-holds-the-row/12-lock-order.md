The fence keeps one item's record right. This step is about many items at once.

Suppose two workers each write a batch, and the batches overlap in opposite orders. Each locks a row the other wants next, and the database has to kill one of them. The defence is that every writer locks rows in the same order, by primary key. With one order, overlapping batches queue up instead.

`writeItems` is where the claim's writers get that order. The sort happens on the way in, so a writer added later inherits it, and the SQL orders the rows again before locking them. Key and holder are sorted as a pair, because the statement joins the two arrays by position and a mismatch would present somebody else's name.

`Claim` doesn't follow the order, and doesn't need to: `SKIP LOCKED` never waits, and something that never waits can't be part of a deadlock.

`retrier` is the backstop, not the plan. It re-runs a statement Postgres rejected with a deadlock or a serialization failure. It recognises only Postgres's error codes, so on MySQL and SQLite the first failure is returned.
