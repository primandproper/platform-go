This is the whole of what "present" does for billing, and every block in the walk repeats it:

1. `if cfg.Billing != nil` is the composition decision. There is no second condition.
2. `do.ProvideValue(i, cfg.Billing)` registers the sub-config under its own type, which is how the bridge finds it without knowing `service.Config` exists.
3. `billingcfg.RegisterStore(i)` is the package's own bridge. `service` never calls a constructor.

When the section is nil, nothing is registered under `billing.Store` at all. That matters more than it looks: there is no default store, no noop store, nothing for a dependent to resolve by accident. A dependent that treats absence as a noop gets its noop, and one that needs the store fails with `do`'s not-found error.

The comment above the block shows the other boundary. Billing's plan source and its privacy collector are not registered here, because both take a function that expresses a judgement a deployment makes, and no environment variable can express a function. The same sentence recurs through this file for every store: `service` defines no domain types, so anything that is Go rather than configuration arrives on the injector from the application.

Press `j` to follow `RegisterStore`.
