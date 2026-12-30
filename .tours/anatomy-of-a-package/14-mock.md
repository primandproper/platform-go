The whole mock package is this directive and the file it writes. `moq` generates one mock per interface named on the line: `StoreMock`, `ListStoreMock`, `SignupStoreMock` and `HooksMock`.

It is its own package (`waitlistsmock`), so nothing in `waitlists` imports it, and its stated audience is external: tests elsewhere that need a `waitlists.Store` without a database. The package's own store tests run against SQLite and containerized databases.

Two consequences of generating it:

- Changing a method on `Store` or `Hooks` means running `make generate`, or the mock stops compiling against the interface it claims to satisfy.
- A moq mock implements the interface outright. For `Hooks`, that makes a mock-based consumer the one that breaks when a method is added, where an embedder of `NoopHooks` would not. The comment on `NoopHooks` says this can be what you want.

`testify/mock` is banned module-wide, so this is the only mocking style you will find.
