The bridge lives in the config package, not in `service`. A consumer wiring three packages by hand calls the same function `Register` does.

Read the body as a dependency list with two kinds of entry:

- **Required**, via `do.Invoke`: a `context.Context` (the caller's, because it owns the service's lifetime), this package's `*Config`, and a `database.Client`. A miss comes back as an error rather than a panic. Billing configured with no `Database` section therefore registers cleanly and fails only when the store is invoked, which for a service built through `New` is at startup.
- **Optional**: observability goes through `observability.InvokePillars`, which treats "nobody registered one" as fine and "the registered one failed to build" as an error. Hooks go through `recordingcfg.InvokeHooks`.

The `if hooks != nil` at the end is the shape "absent means noop" takes everywhere in the module: an absent thing becomes no option at all, and the constructor's own default applies. The bridge never picks the noop itself.

The provider returns `billing.Store`, the interface, even though constructors return concrete types. The consequence is that the interface is the injector key: `transports.go` asks for a `billing.Store` and never names this package.

Press `j` to follow `InvokeHooks`.
