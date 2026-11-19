The parts, by where they live:

| Part | Where |
| --- | --- |
| The contract | `store.go` |
| The SQL implementation | `sqlstore.go`, with the methods split across `lists.go` and `signups.go` |
| Options | `options.go` |
| Hooks | `hooks.go`, with a ready-made implementation in `recording.go` |
| Statements | `internal/queries` (the source), `internal/waitlistsdb` (the generated querier) |
| DDL | `migrations/`, one `.sql` per dialect |
| Mock | `mock/` |
| Wiring | `config/` |

Everything else in the folder is a surface built on top of the store: `grpc/`, `mcp/`, `privacy/`, the proto bindings, and the error mappers. They are out of scope here. The root package imports none of those subpackages, so a service can take the table and none of the transports.

`doc.go` is worth reading on its own. It is where the package argues for its domain decisions; this tour is about the shape those decisions sit in.
