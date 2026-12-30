Back in the store, this is where the write's arguments become the statement's parameters. The line to look at is `Scope: scope`.

`CreateCommentParams.Scope` is a `tenancy.Scope`. The generated querier passes it to `ExecContext` as is, and `database/sql` asks it for its value through `driver.Valuer`. An unset scope makes `Value` return `ErrNoScope`, so the statement never reaches the server.

This is the second of the three tenancy obligations in CLAUDE.md: scope in the query, "binding the `Scope` itself rather than a string derived from it, so an unset scope is a driver error instead of a wider result set". Had this line read `scope.Owner()`, an unset scope and `Global()` would both bind `""`, and the forgotten scope would silently become the global one.

It also means the `scope.Validate()` at the top of `CreateComment` is not the only guard. It produces the better error, earlier. If a future store method forgets it, the bind still fails.

Note the function takes `scope` as its own parameter and does not read `c.Scope`, for the reason the previous step gave.
