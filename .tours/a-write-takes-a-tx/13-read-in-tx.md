The edge case is the read's wider type being used for what it was widened for.

`UpdateComment` and `ArchiveComment` go through this helper. Inside the transaction it calls `s.store.GetComment(ctx, tx, req.scope, commentID)`: a *read* method, handed the `Tx`. That compiles because `Tx` embeds `SQLQueryExecutor`. The same method is called with `s.client.Reader()` by the read RPCs.

The comment on `mutate` says why the read is inside and not in front. An ownership check standing ahead of a write reads through one connection what the write acts on through another. With both on one transaction, the row the authorizer was shown is the row the write lands on, and a comment archived by somebody else in between makes the write itself report `ErrCommentNotFound`.

Two things to carry away:

- Which executor a read gets is the caller's decision, and it is a correctness decision. Passing `Reader()` here would compile and would reintroduce the race, possibly against a replica that has not caught up.
- Nothing static catches that choice. The types permit both, by design. primitives-go's `database/convention_test.go` pins that a read given a `Tx` sees that transaction's uncommitted writes; it does not, and cannot, check that a caller who needed that passed the `Tx`.

The refusal handling at the bottom (returning `refusal` around the transaction) is about gRPC status mapping and is not part of this tour's subject.
