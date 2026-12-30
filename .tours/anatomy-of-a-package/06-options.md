Everything a caller may leave out is an option, and leaving it out is how a caller asks for none of it. The comment on the type gives the reason: each of the three observability dependencies is optional, and a positional parameter would make a caller that wanted none name all three, usually as noops.

Scroll the file and two kinds of option show up:

- The observability ones (`WithStoreLogger`, `WithStoreTracerProvider`, `WithStoreMetricsProvider`, `WithStorePillars`) store what they are given, nil included. The constructor resolves nil to a noop afterwards.
- The behavioral ones (`WithClock`, `WithHasher`, `WithHooks`) ignore nil and keep the default, so a nil can never leave the store without a clock, a hasher or hooks.

`WithStoreTracerProvider` takes a provider and not a tracer so that spans carry this package's instrumentation scope instead of the caller's.

Options apply in order, so `WithStorePillars(p)` followed by a single override does what it reads as.

Note the names: the leaf uses `WithStoreLogger`, the config subpackage uses `WithLogger`. They are two `Option` types in two packages, and the config one forwards to the leaf one.
