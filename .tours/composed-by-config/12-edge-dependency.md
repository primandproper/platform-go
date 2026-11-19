The validation list is empty rules by design, so this closure is an exception that has to justify itself, and the comment does. `dataprivacy` runs its exports and erasures as operations. A service configured for privacy requests and not for operations would resolve a `Service` that accepts a subject's request, records it, and has nothing anywhere that will ever fulfill it: discovered thirty days later by the subject rather than at boot.

That is the bar for a cross-subsystem rule here: the alternative has to be silence. There are three in the method, and all three clear it:

- `DataPrivacy` requires `Operations` (this one).
- `Recording` requires `Audit`, `Webhooks` and `Outbox`, since the block only says where entries are filed and would otherwise be a filing rule over a log nothing writes to.
- `GRPCWeb` requires both servers, and `Cookies` when its refresh-token cookie is on. It is checked ahead of the struct so its sentinel survives, because ozzo's errors do not unwrap.

Most dependencies between sections are not rules, because they are not silent. They fall into the two outcomes from [the previous steps](docent:step/absent-or-broken):

- **Loud at boot.** `PasswordReset` needs `Identity` for its directory. Nothing validates that. The bridge invokes the store, the invoke fails, and `New` returns an error naming both ends.
- **Quietly narrower, by design.** In `registerDurableWorkflows`, the saga's outbox publisher is registered only when `Saga` and `Outbox` are both present. Without an outbox the saga worker resolves its publisher optionally and still advances instances.

So when adding a section that leans on another, the question to ask is which of the three it is: fails loudly on its own, degrades in a way the package chose, or would accept work it can never do. Only the last earns a rule here.
