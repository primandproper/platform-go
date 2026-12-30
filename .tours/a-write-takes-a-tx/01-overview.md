Every exported store write in this module reads `(ctx, tx database.Tx, scope tenancy.Scope, ...)` and every exported read reads `(ctx, q database.SQLQueryExecutor, scope tenancy.Scope, ...)`. Those two signatures carry two separate claims:

- **The caller is already in a transaction.** A `Tx` can only be produced inside `Client.WithTransaction`, so a write that takes one cannot be called from outside one.
- **The caller said whose data this is.** A `tenancy.Scope` has no usable zero value, so a call that forgot the tenant fails instead of matching everything.

This tour follows one write, `comments.Store.CreateComment`, from the gRPC handler that opens the transaction down to the `scope` column in the table. Along the way it stops at the two types (they are declared in primitives-go, so they are quoted here, not shown) and at the checks that hold each claim: one lint rule and three convention tests.

By the end you should be able to say, for any store method in the tree, what the compiler guarantees about it, what a test guarantees, and what is left to the method's own documentation.

`comments` is the example because it is a plain case: one table, hooks, a gRPC surface, no carve-outs. The stores that leave the rule (`workqueue`, `shredding`, `rbac`, the delivery workers) each say why on the method that takes no `Tx`; they are not on this path.
