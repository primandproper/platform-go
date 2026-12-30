Every config package that builds a store with hooks resolves them here, in one order:

1. A `Hooks` the application registered under `H`. This is how a deployment records differently, or silences one package by registering its `NoopHooks` by name.
2. The package's `RecordingHooks`, built over the registered `*recording.Recorder`, when there is one.
3. The zero `H`, which the caller passes on as no option, so the store's own `NoopHooks` default applies.

So the audit entry and outbox event beside every billing write are switched on by presence two levels up. Back in `Register`, `recordingcfg.Register` is called only when `cfg.records()` is true, meaning `Audit`, `Webhooks` and `Outbox` are all configured. Configure the three and step 2 finds a Recorder. Leave one out and step 2 finds nothing, falls to step 3, and the store runs with noops. No flag is consulted anywhere.

The rule that keeps this from being dangerous is in the doc comment: absence is the only thing either lookup absorbs. A `Hooks` or a Recorder that is registered and fails to build is returned as an error rather than falling through, because a store that quietly ran the noop in place of hooks somebody registered would commit every write with none of the companions they asked for.

That fall-through has one known surprise, and the package says so out loud: a service with `Audit` configured and no Recorder has a log that platform store writes never reach. `New` logs a warning for exactly that case rather than refusing it, since it cannot tell that service from one that writes its own entries.
