The README makes one claim about every package that owns a table:

> Its statements are rendered into a checked corpus and executed through a generated querier, so a column renamed in a migration is a failed generate rather than a runtime scan error.

This tour follows one statement through every stage that sentence compresses. The statement is `GetSubjectKey`, the single-row read in `shredding`, chosen because that package has three statements and one table, so nothing else is in the way.

The path, in the order the data moves:

1. The statement is authored as a Go function call over column lists.
2. It is rendered once per dialect into a committed `.sql` file (the corpus), and a test fails when the committed copy is stale.
3. The package's migrations are rendered into schema files at the empty table prefix.
4. `unison.yaml` hands both to sqlc, which analyzes them, and to sqlc-gen-unison, which emits one set of Go types and one query file per dialect.
5. The hand-written `SQLStore` picks a dialect at construction and calls the generated querier.
6. CI regenerates everything and fails on any diff.

The last step breaks it on purpose: a column renamed in a migration, and exactly which gate stops it.

Two generators are involved and they are easy to conflate. `go generate` (via `make generate`) writes the corpus. `make unison` writes the schema files and the Go package. They are separate make targets and separate CI jobs.
