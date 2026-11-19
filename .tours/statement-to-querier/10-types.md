The first thing unison emits, and the first generated Go on this path. Everything under `internal/shreddingdb` carries the `DO NOT EDIT` header and is never hand-edited: a wrong line here is fixed in the migrations, the column lists or `unison.yaml`, then regenerated.

`GetSubjectKeyRow` is the result shape of the statement, and there is one of it for three dialects. This is a shared file: every dialect's sqlc run writes it, and the three writes agree because the three analyses agreed.

Read the field types as sqlc's conclusions about the schema, not as anyone's choice:

- `WrappedKey []byte` because the column is `BYTEA` (and its equivalents).
- `CreatedAt time.Time` because `created_at` is `NOT NULL`.
- `ShreddedAt *time.Time` because `shredded_at` is nullable.

The field names are the column names. This struct is therefore the point where a schema fact becomes a Go identifier that hand-written code depends on, which is what makes the compiler the last gate in the final step.

`GetSubjectKeyParams`, just above, is the same thing for the arguments: its fields are named from the `sqlc.arg(...)` names in the corpus.
