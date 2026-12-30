The other input. This is the hand-written DDL a consumer creates the table with, one file per dialect, embedded by `shredding/migrations` and rendered through primitives-go's `database/ddl`.

It is a template, not runnable SQL: `{{PREFIX}}` stands where the consumer's table namespace goes, and `migrations.SQL(d, prefix)` fills it in. A consumer hands the result to their own migration run, because the platform deliberately ships no numbered migration file (a platform-owned number would collide with the consumer's own).

For this tour the file's role is narrower. It is the single source of truth for what columns exist, and `GetSubjectKey` projects five of the seven declared here. Everything sqlc knows about the table is derived from this file, so this is the file a rename starts in.

The comments stay here too. They do not survive into what sqlc reads, which is the next step.
