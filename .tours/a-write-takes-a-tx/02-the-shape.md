The rule is easiest to see where a write and a read sit next to each other. `CreateComment` takes a `database.Tx`; `GetComment` takes a `database.SQLQueryExecutor`; both take the `tenancy.Scope` third.

The write takes the narrow type because, as the interface comment above puts it, a comment is rarely the only row a consumer writes. The audit entry and the outbox event are the same fact as the row, and a store that opened its own transaction would leave them to land in a second one. There is no variant of any write here that opens a transaction, so that mistake has no spelling.

The read takes the *wider* type on purpose. `Tx` satisfies `SQLQueryExecutor`, so one `GetComment` serves a caller holding `Client.Reader()` and a caller inside a transaction, and the second sees its own uncommitted writes. Narrowing the read to `Reader()` would have it read a database that does not yet hold the row its caller just wrote; narrowing it to `Tx` would force every page render into a transaction it has no use for.

The scope is a positional argument on every method, with no variant that omits it. The rest of the tour is each of these three parameters being made true.
