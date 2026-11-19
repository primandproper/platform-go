A service built on `samber/do` meets the package here. `RegisterStore` asks the container for four things and builds the rest.

Three choices in it recur in every `config/do.go`:

- Observability comes from `observability.InvokePillars`, not `do.MustInvoke`. A container that registered no logger, tracer or meter still wires up, and one whose registered exporter failed to build returns an error, so a broken exporter cannot pass for a deliberate noop.
- Hooks are resolved in a fixed order: one the application registered, then `RecordingHooks` if a `*recording.Recorder` is registered, then nothing. "Nothing" appends no option at all, which leaves the store on its `NoopHooks` default.
- The registration is keyed on the interface, `waitlists.Store`. The type argument is inferred from the provider's return type, so it is spelled once.

Everything optional travels as an `Option`. The last line hands off to `NewStore`. Press `j` to follow it.

How the application reaches this function, and what decides whether it is called at all, is [Composed by config](docent:tour/composed-by-config.tour#register).
