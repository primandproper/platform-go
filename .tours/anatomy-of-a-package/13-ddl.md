One table, in the Postgres spelling. `mysql.sql` and `sqlite.sql` beside it declare the same columns in their own types.

Things here that every schema in the module shares:

- `{{PREFIX}}` in front of every table and index name. It is substituted at render time from the prefix the consumer configured, and it is the same prefix `NewSQLStore` hands the querier.
- `scope TEXT NOT NULL` with no default, where the other text columns default to `''`. The empty string is `tenancy.Global()`, a real scope, so a default would hand the global scope to any write that forgot the column.
- `created_at` with a database-side default. The creation time is the database's, so two application instances with different clocks cannot disagree, and it is why `CreateList` reads the column back.
- `archived_at` as the soft delete, with the indexes below filtered on it being null.

The dialect files are separate, hand-written schemas and not one template, because the differences are structural. MySQL has no partial indexes, so its version puts `archived_at` inside the index key and declares the indexes inline in the `CREATE TABLE`. Its text columns are bounded `VARCHAR`s, because an indexed column there needs a bounded length and a `TEXT` column cannot carry a default.

The comments in these files carry the column-level reasoning. When a schema decision looks odd, the `.sql` is where it is argued.
