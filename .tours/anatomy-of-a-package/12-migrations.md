The `migrations` subpackage is a few lines of Go around three embedded `.sql` files. It exports four functions (`Statements`, `SQL`, `Tables`, `ValidatePrefix`) and all four delegate to this one `ddl.Schema` value.

The shape follows from a decision stated at the top of the file: the platform ships no numbered migration file. Migration numbers are global per consumer, so a number chosen here would collide with the consumer's own. The package renders DDL for a dialect and a prefix, and the consumer picks the version, typically by handing `SQL(...)` to `migrate.WithGeneratedMigration`.

`Tables` reads the table names out of the DDL instead of keeping a list beside it, so it cannot go stale when a table is added.

This is a `ddl.Schema` and not a `ddl.Migrations` because these tables have not changed since they shipped. CLAUDE.md states the rule for when they do: the first change converts the package to an ordered run of versioned schemas, with version 1 byte for byte what the first tag shipped. A shipped `.sql` is never edited in place, because `CREATE TABLE IF NOT EXISTS` would apply the edit to fresh installs and skip every existing database.
