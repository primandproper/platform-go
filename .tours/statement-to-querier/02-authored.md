This one line is the statement. Nobody typed `SELECT`.

`ReadQuery` is primitives-go's `database/querygen`, and it is handed a name, a table, a column list and the predicates that address a row. `RecordColumns` is the projection, `keyMatches()` is `(subject_type, subject_id)`. The package doc gives the reason the statement is data instead of text: the column list has two consumers, the generator that renders the SQL sqlc checks and the querier the store executes, and "a column list spelled in both places could differ in one name, and the symptom would be a check that passes over SQL nobody executes."

What is absent is also a decision. There is no id predicate because the list names no id column, and no archived predicate because `RecordColumns` leaves `archived_at` out: a tombstone is the evidence a destruction happened, and a read that hid one would report a shredded subject as one that never had a key.

The column names are exported constants further up this file (`SubjectTypeColumn`, `WrappedKeyColumn`, ...). Remember `WrappedKeyColumn`: the last step renames it.
