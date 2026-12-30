Now break it. Rename `wrapped_key` to `key_ciphertext` in `shredding/migrations/*.sql` and change nothing else.

The committed Go still compiles, and that is the danger the pipeline exists for: `shreddingdb` still says `wrapped_key`, and against a database created from the new DDL the first `Load` would fail at runtime. Three gates stop it earlier, cheapest first:

1. **`make test`.** `TestColumns_AreTheColumnsTheDDLDeclares` (in `shredding/internal/queries`) fails with "wrapped_key is not in the postgres DDL", once per dialect. No tooling involved.
2. **This workflow.** `make sqlc_compile` renders each schema from the migrations on the fly, copies the committed corpus beside it, and runs `sqlc compile`, which type-checks and emits nothing. `GetSubjectKey` projects a column the schema no longer has, so sqlc refuses, naming the column. The comment highlighted here is the README's sentence from the other side: a compile failure naming the column, where at runtime it is a scan error naming nothing. The script calls this "the faster gate", because it needs no plugin and no private module.
3. **`make unison`.** The loop re-renders `migrations/schema/*.sql`, then unison runs sqlc per dialect and the analysis fails the same way. This is the README's "failed generate", and in CI it is the `unison` job failing in its `Regenerate` step, before the drift check runs.

Now finish the rename properly, because the last gate only appears then. Change `WrappedKeyColumn` in `queries.go`, run `make generate` (the corpus is rewritten and `TestRender_MatchesTheCommittedFiles` passes again), then `make unison format`. Analysis succeeds, and unison emits `GetSubjectKeyRow.KeyCiphertext` where `WrappedKey` was. `recordFrom` in `sqlstore.go` no longer compiles. The schema change has arrived in hand-written code as a compiler error at the one line that names the field.

Rename it in only one dialect's migration and the result is the same class of failure with a narrower blast radius: that dialect's analysis fails while the other two pass.

What none of this catches is drift no statement touches. A column no query names can change freely as far as sqlc is concerned; for the `Columns` list, the substring test in gate 1 is the only check.
