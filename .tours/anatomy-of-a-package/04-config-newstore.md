`NewStore` is the seam between configuration and the leaf constructor. Its signature is the house shape for every config subpackage: `ctx, cfg, deps..., opts ...Option`. The only positional dependency is the `database.Client`, because that is the one thing this function cannot build.

The order inside matters:

1. `EnsureDefaults` runs before `ValidateWithContext`. An unset field with a documented default is not a validation failure, and validating first would make the common case one.
2. The config-derived options go first and `options.store` is appended after, so anything passed through `WithStoreOptions` overrides what the config said, the table prefix included.
3. The store is assigned to a variable and returned only after its error is checked. `NewSQLStore` returns `*waitlists.SQLStore`, and returning that straight through a `waitlists.Store` result would turn a nil pointer into a non-nil interface on the error path.

The `Config` above it has one field, `TablePrefix`. The package doc says what was kept out and why: the catalog of lists is rows, not environment, and the hasher is an option because changing it orphans every digest already written, which a restart should not be able to do.

Validation of the prefix is delegated to `migrations.ValidatePrefix`, so it is checked against the identifiers it actually renders.
