The last hop is the table. `scope` is `TEXT NOT NULL` and has no `DEFAULT`.

The omission is the point, and it reads as an oversight because nearly every other text column in the module's schemas carries `DEFAULT ''`. The comment above the table gives the reason: the empty string is not "unset", it is `tenancy.Global()`. A default would hand the global scope to any write that forgot the column, and the row would land in a tenant no scoped read was looking in. `NOT NULL` with nothing to fall back on makes that write fail.

This is the column half of the same idea `Scope.Value` implements in Go. The store always binds a scope, so the default would never fire for this module's own writes; it matters for a writer that did not come through the store.

So a single-tenant deployment gets its "behaves as before" property from the store binding `Global()` on every write, not from the column tolerating a write that left it out.

The scope is also its own column, not a prefix encoded into another one. A composite key like `"<accountID>:<eventType>"` would scope by construction but could not be indexed, filtered or enumerated as two facts.

A test near the end of the tour enforces the no-default clause across every schema in the module.
