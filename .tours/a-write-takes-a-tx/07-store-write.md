Now the other side of the call. The store's write has the signature the interface promised, and the first thing it does is refuse the two values the types still let through.

- `tx == nil`: `Tx` is an interface, so nil compiles. It is `ErrNilExecutor`.
- `scope.Validate()`: the zero `Scope` compiles too. It is `tenancy.ErrNoScope`, here, before any statement is sent.

Everything below the highlighted range runs on `tx`: the parent lookup for a reply, the insert, the read-back that answers the caller, and the hook. None of it reaches for a connection of the store's own.

`NewSQLStore` does take a `database.Client`, but its comment says the client is taken for its dialect and nothing else, and the store keeps no reference to it. That is the general rule in CLAUDE.md applied to this store: a constructor takes a client for `Reader()`, `Dialect()` or `CurrentTime()` as each store needs, never for its writes. `comments` needs only the second, so it has no connection of its own to misuse.
