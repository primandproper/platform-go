A consumer does not copy this struct, it embeds it. Fijo's `internal/config.Config` embeds `service.Config` with no `env` tag so the fields promote: its JSON has `database` beside its own `auth`, and its environment reads `FIJO_DATABASE_*`.

Every subsystem field is a pointer, and every one carries `env:",init"`. The comment above the type gives the reason: without the tag, env parsing skips a nil pointer, and `DATABASE_WRITE_CONNECTION_HOST` is silently never read. A deployment has to be able to switch a subsystem on from environment variables alone.

The cost is the thing the rest of the path has to undo. The tag allocates every pointer whether or not anyone wanted the subsystem, so straight after parsing, all of these are non-nil and nil-ness records only that parsing ran.

Two things here are deliberately not pointers or not here at all:

- `Observability` (just below the highlight) is a value. Every service has the four pillars, and a pillar naming no provider is already its own noop, so absence has nothing extra to mean.
- The generic subsystems (`cache.Cache[T]`, `sessions`, `timers`, `workqueue`, the search indexes) have no field. They are registered per concrete type, with a type argument no config can supply, so they stay explicit calls on the injector this package does not hide.
