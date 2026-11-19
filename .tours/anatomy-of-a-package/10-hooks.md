`Hooks` is how a consumer attaches the companions every write owes (an audit entry, an outbox event) without wrapping the `Store`. There is one method per write, each called after the write's statements have landed, each handed the same `Tx`.

The comment gives the argument for having it. A wrapper has to reimplement every method to call through, and has to re-read rows the store already read. A hook is handed them: the row before a withdrawal blanks it, both sides of an update.

Three properties to carry to other packages:

- Every method is "After". A hook cannot veto; returning an error aborts a decision already taken, and rolls the caller's transaction back with it.
- A hook runs with a write transaction open, so slow or network work belongs behind an outbox row the hook enqueues.
- It is one interface, not a function per write, so a recording layer is one type. Embed `NoopHooks` (further down this file) and a method added later arrives as a no-op instead of a compile failure.

`NoopHooks` is also what a store built without `WithHooks` runs, which is why `CreateList` could call `s.hooks` unconditionally.

Not every data-owning package has hooks. `series` and `metering` do not.
