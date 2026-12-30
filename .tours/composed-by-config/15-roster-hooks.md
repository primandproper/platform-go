[Recording by presence](docent:step/absent-means-noop) makes a promise on behalf of every store: configure `Audit`, `Webhooks` and `Outbox`, and each platform write gets an entry and an event on its own transaction. The promise is only as good as the pairing between a store's writes and its `Hooks` interface, and that pairing can rot without failing anything. A write added to a `Store` later still compiles, still passes its package's tests, and commits its row with nothing beside it. Each package's hooks suite names the writes it exercises by hand, so the forgotten write is exactly the one nobody added there.

So the pairing is read off the interfaces by reflection:

- Every `Store` method whose second parameter is a `database.Tx` must have an `After<Method>` on that package's `Hooks`.
- Every `After` method must name a write that exists.
- A write that takes a `Tx` and owes no hook is an exemption carrying its reason, and an exemption that has a hook, or names no write, fails.

`TestEveryHooksPackageIsRostered`, just below, closes the loop the same way the last two steps did: it scans the tree for `type Hooks interface` and fails any package on neither the `stores` list nor the `services` list.

That is the end of the path. A section of the config is present or it is not; presence registers lazy providers; absence is nothing on the injector, which dependents read as a noop or a named failure; `New` makes all of it true at startup; and the rosters here are what stop a new package from sitting outside that story unnoticed.
