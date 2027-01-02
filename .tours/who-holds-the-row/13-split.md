MySQL has `SKIP LOCKED` but no `RETURNING`, and SQLite has neither, so there a claim is three statements: select the due rows, lease them, read back the ones carrying this claim's name.

The transaction is what makes those three one claim. On MySQL, the first read's row locks last until commit, so no other claimer can pick the same rows in between. On SQLite there is only one writer.

Asking for the rows by name, not by the keys it selected, means the worker is told about what it actually holds.

`reclaimed` has to be carried over from the first read, because the lease in the middle overwrites the value it came from.

The promises are the same on all three databases, and one test suite, `TestWorkQueue_Containers`, runs against each. SQLite's part always runs. The Postgres and MySQL parts need `RUN_CONTAINER_TESTS`.
