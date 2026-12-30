The second convention test is the only check in the tree that reads store signatures, and what it reads is the convention itself.

For each rostered package it reflects over the `Store` interface and treats a method as a write when its second parameter (index 1, after `ctx`) is `database.Tx`. Each such write must have an `After<Name>` method on that package's `Hooks`, or an exemption with a reason; each `After` method must name a real write. The motivation is in its `doc.go`: a write added to a `Store` later with no hook still compiles and commits its row with no audit entry and no outbox event beside it.

So the positional rule, `tx` second, is load-bearing here. A write that put its `Tx` anywhere else, or took a `SQLQueryExecutor`, would be invisible to this test and silently owe no hook.

That is also the boundary of what is enforced. Pulling the whole tour together:

| Claim | Held by |
| --- | --- |
| A `Tx` exists only inside `WithTransaction` | the unexported marker, plus `forbidigo` on `NewTxForTesting` (`make lint`) |
| An unset scope never reaches the database | `Scope.Value`, with `Validate` in front |
| Every statement names the scope | each store's `TestRender_Scopes...` (`make test`) |
| No scope column has a default | `internal/scopeddl` (`make test`) |
| Every `Tx` write has its hook | this test (`make test`) |
| Every exported write takes a `Tx` at all | nothing mechanical in this repository |

The last row is the honest one. A new store method that took a `database.Client` and opened its own transaction would pass every check above. The README's position is that leaving the rule is allowed for a stated reason, and that the method which takes no `Tx` says why on itself; that is a review obligation. primitives-go's `database/convention_test.go` pins the shape as a worked example, not as a sweep of this module's stores.

The other `internal/` packages nearby guard different rules: `sqltier` (every package holding SQL is classified, and `comments/internal/commentsdb` is on it as a checked corpus) and `tiercheck` (every package is classified domain or root). `txcount`, seen earlier, is not a check at all: the hooks tests use it to prove a store built without hooks sends no extra statement.
