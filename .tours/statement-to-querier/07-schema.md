sqlc cannot analyze a template, so the same `queriesgen` command has a second mode. With `-schema <dialect>` it prints `migrations.SQL(d, "")`: the DDL at the empty prefix, which makes the table name `shredding_subject_keys`, the same canonical spelling the corpus uses.

The comment gives the reason the prefix is empty and not configurable: an identifier is not a bind parameter in any of the three engines, so sqlc can only resolve the name that is literally in the text. The consumer's real prefix comes back at construction, in the generated package.

The output is redirected into `shredding/migrations/schema/<dialect>.sql`, and those files are committed. They are generated, by `make unison`, and never edited by hand. The reason they are rendered and not maintained is in the script that produces them: the migrations are "the single source, so there is no hand-written schema copy to drift."

So one small command does both halves of the generator's input: no flags writes the corpus, `-schema` prints what the corpus is checked against.
