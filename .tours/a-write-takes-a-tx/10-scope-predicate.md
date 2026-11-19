The SQL is not written by hand. This package renders its statements through primitives-go's `querygen` into `postgres_generated.sql` and its siblings, sqlc checks them against the package's own schema, and the store executes the generated querier.

`scope := querygen.Match{Column: ScopeColumn}` is passed to every statement builder that keys on anything. In the rendered file that becomes, for the edit:

```sql
WHERE archived_at IS NULL
	AND id = sqlc.arg(id)
	AND scope = sqlc.arg(scope);
```

The insert is the exception the comment names: an INSERT keys on nothing, so it carries the scope as a column it stores. `reads`, just below, does the same for the get and the paged lists.

This is the third obligation, "no read path that omits it", and it is held by a test over the rendered text, not by review. `TestRender_ScopesEveryStatement` in `queries_test.go` beside this file renders every dialect and requires that each statement names the scope column, and that each statement with a `WHERE` contains `scope =`. A statement added without one fails there.

For a store that does have a legitimately unscoped statement (an operator's `...AcrossScopes` read, a worker's drain), the same test is where the exception is pinned by name. `issuereports` is the worked example the README cites; `comments` has no exception to pin.
