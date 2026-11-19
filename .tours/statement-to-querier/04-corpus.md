This is the corpus: `Render(dialect.Postgres)` behind a generated-code header, committed. There is a sibling file for MySQL and one for SQLite.

It is written by `shredding/internal/queriesgen` run with no flags, which is what the `//go:generate go run ./internal/queriesgen` directive at the bottom of `shredding/doc.go` invokes. That makes it `make generate`'s output, not `make unison`'s.

Three things about the text matter downstream:

- `-- name: GetSubjectKey :one` is sqlc's annotation. The name is the join key across the three dialect files: unison emits one Go method per name, so the same name must carry the same shape in every dialect.
- `sqlc.arg(subject_type)` names the parameter, and the name comes from the column constant. That is how `GetSubjectKeyParams.SubjectType` gets its field name later.
- The table is spelled `shredding_subject_keys`, with no prefix. sqlc resolves table names when it runs, and an identifier is not a bind parameter in any of the three engines, so the canonical name is the only one it could analyze.

`FileName` in `queries.go` explains the `_generated` suffix: a path is what a reviewer sees in a diff and what CI's glob selects, and these are files whose answer to "this line is wrong" is to edit something else.
