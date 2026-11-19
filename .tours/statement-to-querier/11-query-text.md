The per-dialect half. This file is written only by the Postgres run; `queries_mysql_generated.go` and `queries_sqlite_generated.go` are its siblings.

Compare the constant with the corpus entry from earlier. It is the same statement with two mechanical changes:

- `sqlc.arg(subject_type)` became `$1`. The MySQL file carries `?` and the SQLite file `?1`. Placeholder style and argument order are per dialect, which is why they live in this file and not a shared one.
- Every table identifier gained a `{{prefix}}` marker. Unison places it from sqlc's catalog, so it marks identifiers that are actually tables and not words that look like them.

Below the constants, `newPostgreSQL(prefix)` substitutes the marker once per statement with `strings.ReplaceAll` and holds the results on a struct. Nothing rewrites SQL at query time.

Below that, the `GetSubjectKey` method on `postgresqlQueries` binds `arg.SubjectType, arg.SubjectID` in this dialect's order and scans into the shared `GetSubjectKeyRow`. The scan list and the projection are emitted from the same analysis, which is the mechanical content of "not a runtime scan error": there is no hand-maintained correspondence between a column list and a `Scan` call left to get wrong.
