`make unison` is a one-line target over this script, and this loop is the whole of generation. For each component in the roster above it:

1. Runs `queriesgen -schema <dialect>` and redirects the output into `migrations/schema/<dialect>.sql`. Schema first, so sqlc always analyzes against DDL rendered from the migrations as they are right now.
2. Runs `unison generate` once per `unison*.yaml` in the package directory. Most packages have one; `workqueue` and `operations` have a second for the dialects whose statement shapes unison refuses to converge into one querier.

Above the loop, the script installs both tools at pinned versions (`.sqlc-version`, `.unison-version`), unison into the gitignored `artifacts/bin`. The reason is in its header: unpinned, the generated-files check becomes "a report on which machine ran it".

Two things this loop does not do:

- It does not write the corpus. It reads the committed `*_generated.sql` through `unison.yaml`. If you changed a column list, `make generate` comes first.
- It is not part of `make generate`. The Makefile says so on the target: the unison toolchain is a pinned download that almost no `go generate` run needs, and CI diffs its output in a separate job.

The dialects are listed per component because a roster is a property of the package. Each list has to match the keys of that package's `schemas:` maps; nothing in this script checks that it does.
