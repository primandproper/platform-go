`Register` is a pure function of the config. It does not validate (hand it an unvalidated config and every subsystem is present), and it builds nothing: `do.Provide` stores constructors, so a section costs nothing until something invokes it.

The five `register*` calls are groupings for the reader, not phases. Because registration is lazy, the order between them decides nothing; several comments in this file say "documentation rather than mechanism" about exactly that.

Two lines are about bookkeeping rather than subsystems:

- `providedNames` before and `providedSince` after record the names this one call added. That delta is how `New` later builds everything the config named without a second roster kept beside it. It is the delta, not the whole injector, because the caller's own registrations are the caller's to build when it wants them. It is sorted because `do` lists services in map order, and a boot with two broken subsystems should report the same one every time.
- `do.ProvideValue(i, cfg)` puts the config itself on the injector, so an application hook can read what the service booted with.

`registerErrorMappers` is the one unconditional part of the domain tier. It calls `errormappers.Register()`, which installs every domain package's HTTP and gRPC mapper regardless of which sections are set. The comment on it records why presence does not apply: the mapper registries are process-global rather than per-injector, an unused mapper costs one comparison against a sentinel the process cannot produce, and the expensive mistake is an operation answering 500 because a config field was nil when the mappers were installed.

`registerHealth` is similar in spirit: the registry is config-less, but it is a reading of what else got registered, which only the composition root can answer.
