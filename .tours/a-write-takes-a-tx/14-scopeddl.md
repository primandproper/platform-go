The first of two convention tests. These are ordinary Go tests in `internal/`, so `make test` runs them (`.scripts/test.sh` runs `go test ... ./...` over every package), not `make lint`.

`internal/scopeddl` holds the "no `DEFAULT`" clause from the column step, for every schema in the module at once. It walks every `.sql` under a `migrations` directory, treats a column named `scope` or ending in `_scope` as a tenancy column (so `subject_scope` is found and OAuth's `scopes` is not), and this test fails any whose definition carries a default.

Its `doc.go` explains why it exists as a module-wide test: the clause reads as an omission, the neighbouring columns all say `DEFAULT ''`, and two packages' DDL predated the rule with exactly that shape.

The two tests below this one are what stop it passing vacuously. The found columns are compared against a hand-recorded map, `tenancyColumns`, in both directions: a schema that grows a scope column fails until it is recorded, and a recorded column that vanishes fails too.

Stated limits, both from the package doc:

- Discovery is by column name. A tenancy column under a third name goes unfound.
- It does not check `NOT NULL`. Two scope columns are primary keys, which implies it everywhere except SQLite, and that ruling was left to whoever makes it.
