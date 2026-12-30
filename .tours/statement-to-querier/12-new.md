The constructor that selects a dialect. All three dialects are compiled into the package; `New` returns the one the caller names, with the prefix substituted.

It returns `Querier`, the interface in `querier_generated.go`:

```go
GetSubjectKey(ctx context.Context, db DBTX, arg GetSubjectKeyParams) (GetSubjectKeyRow, error)
```

One signature per query regardless of dialect, which is the whole product: nothing above this package knows which database is underneath.

Two shapes in this file are worth noticing:

- `Dialect` is an emitted type with one constant per roster entry, not a string, so naming a dialect that was not generated is a compile error instead of an error at startup. The `default` arm exists for a value conjured by conversion.
- `DBTX` is taken per call, not held on the querier. The generated comment gives the reason: running a query inside a transaction is then a different argument, not a different querier. That is what lets one querier serve a store whose methods run on whatever handle they are given.

`db_generated.go`, `types_generated.go` and `querier_generated.go` are the three shared files. A dialect whose analysis disagreed with the others would overwrite them with a different shape, and one of the per-dialect query files would stop compiling against them.
