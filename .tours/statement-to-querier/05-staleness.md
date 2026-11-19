A committed file that is supposed to equal a function's output needs something to hold the two together. This is it, and it runs in `make test`, not only in CI.

The test reads each committed `.sql`, strips the header (which belongs to `queriesgen`, not to `Render`), and requires byte equality with `Render(d)`. The comment states what is being protected: the value of running sqlc over these files is that they are the statements the store executes, so a hand-edit, or a column list changed without regenerating, "would leave sqlc checking SQL nobody runs, which is a green check over an unchecked store."

Further down the same file, `TestColumns_AreTheColumnsTheDDLDeclares` is the other direction: every name in `Columns` must appear in the DDL `migrations.SQL(d, "")` renders. Neither list derives from the other on purpose, so a column added to one and not the other is visible. That test comes back in the last step.

One thing to know: the failure message says to run `make unison`, but `make unison` does not rewrite these files. `go generate` does (`make generate`).
