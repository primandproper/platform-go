`CreateList` is the smallest write in the package, and every other write is this skeleton with more statements in the middle.

1. `s.o11y.Begin` opens the span and logger for the operation, with the scope attached. Every `Store` method starts this way.
2. A nil `tx` is refused. There is no connection to fall back to, and a write that quietly ran outside the caller's transaction is the failure the signature exists to prevent.
3. The scope is validated, then `matchScope` compares it to the entity's own `Scope` field. The argument is what the statement binds; the field is only checked against it. A mismatch is `ErrScopeMismatch`, never a correction.
4. The argument is copied (`created := *list`) and never mutated. The write answers with a new value.
5. `s.q.CreateList` runs the generated statement on `tx`.
6. `created_at` is read back on the same `tx`. The column is stamped by the database, so the store does not supply it, and reading it anywhere else would miss a row that has not committed.
7. The hook runs on the same `tx`. Its error fails the write.

Steps 5 to 7 share one transaction the store did not open and will not commit. That is the property the rest of the package is arranged around.
