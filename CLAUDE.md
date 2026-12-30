# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Go library (`github.com/primandproper/platform-go/v16`) shipping the domain tier
of a cloud-native service: identity, authorization tables, billing, audit,
webhooks, notifications, sagas, work queues, data privacy and the rest — each a
noun with a table, its lifecycle, its transport, its permissions and its privacy
obligations. The infrastructure it is built from — `database`, `cache`, `email`,
`messagequeue`, `observability`, `routing`, `secrets`, `search`, `tenancy`,
`errors` and the rest of the primitives — is `github.com/primandproper/primitives-go/v3`,
which this module requires. Single module, Go 1.27.

## Common Commands

```bash
make format         # Format all Go code (imports, field alignment, tag alignment, gofmt)
make lint           # Run golangci-lint (Docker) + shellcheck + the code tour check
make format lint    # Typical workflow: format then lint
make test           # Run tests (race detector, shuffle, failfast)
make build          # Build all packages
make generate       # Regenerate moq mocks after changing any mocked interface
make proto format   # Regenerate the Go bindings for the .proto files this module ships
make unison format  # Regenerate the sqlc-gen-unison packages (identity's identitydb) + schema files
make setup          # Install dev tools + download deps
```

Run a single test:
```bash
go test -run TestFunctionName ./package/path/...
```

Run tests for a single package:
```bash
go test -race ./cache/...
```

Linting runs in Docker (`golangci/golangci-lint` image). Formatting runs locally with `gci`, `goimports`, `betteralign`, `tagalign`, and `gofmt`.

**This module does not vendor its dependencies.** `go` resolves through the module
cache, and there is deliberately no `vendor/` directory or `make revendor` — a
vendor directory does not track `go.mod`, and once one exists every `go` command in
the tree silently prefers it, so a dependency bump or a branch switch leaves the
next command failing with go's "inconsistent vendoring" wall, printed by whatever
tool happened to run next. The containerised linter gets a bind-mounted module and
build cache (`GO_CACHE`) instead, which is what `vendor/` was really buying.

(primitives-go's `reflection/ast` reads a *consumer's* `vendor/` directory when
one is present. That is a feature of that library and unrelated to how this repo
builds itself.)

## Import Ordering

Import ordering uses `gci` with four sections, separated by blank lines:

1. Standard library
2. `github.com/primandproper/platform-go/v16` (this module)
3. `github.com/primandproper` (org-level packages — primitives-go lands here)
4. Everything else (third-party)

Primitives-go imports are the third section, not a fifth one of their own. It is
the section that already existed for org-level packages, and it is why the split
needed no gci change: `github.com/primandproper/primitives-go/v3/database` matches
`prefix(github.com/primandproper)` and sorts with the org.

The Makefile `THIS` variable must be the full module path (`github.com/primandproper/platform-go/v16`). `format_imports.sh` derives the org prefix from it by stripping any trailing major-version suffix (e.g. `/v2`) and then taking `dirname`, yielding `github.com/primandproper`. If `THIS` is too short, the org prefix collapses toward `github.com`, creating a spurious `prefix(github.com)` gci section.

## Architecture Patterns

**Two tiers, and a new package belongs to one of them.** Check a proposed package against the rule before writing it: **primitives-go ships what every service is built from and no service is** — a provider behind an interface, a transport whose shape is decided by something other than the consumer's domain (a probe, a protocol, a middleware contract, a third party's payload), the database and schema tooling stores are built with, and the cross-cutting values both tiers agree on (`tenancy.Scope`, the `errors` sentinels, `clock`). Nothing in it owns a table. **platform-go ships what a product has**: a noun with a table, its lifecycle, its transport, its permissions and its privacy obligations. The test is whether an application with no users would still need it — if yes, it is a primitive.

The split has landed, so the answer decides which repository a package is written for, not which import path it gets here. The README's "Primitives and Domains" section is where the rule and this module's side of the sort are stated. A new top-level package lands with a row there **and a row in `internal/tiercheck`'s roster**, and the two are checked against each other — the row is the decision, not the paperwork. A package ruled a primitive fails `internal/tiercheck`, because a primitive is a package this repository does not hold; that answer is kept spellable so reaching for it is a failing test with somewhere to send you.

The direction the split bought — primitives-go imports platform-go from nowhere, ever — is enforced from the other side, by primitives-go's `internal/tierguard`. It needs no roster: the answer is the same for every package there, and it checks `go.mod` as well as every import, test files included. A primitive that finds it needs a domain package has found a seam to invert — the domain package exports the value and this module's composition root registers it, which is how `errormappers` works — rather than a dependency to add.

A nested package inherits its parent's tier by longest-prefix match, so a new subpackage is classified by construction; an entry is needed only where a directory sits under a path that belongs to primitives-go. Every one so far is under `authentication/` — `passwordreset` under the engines that hash and issue, `webauthnsessions` under the protocol engine, `oauth2serverstore` under the protocol implementation, among others — and each says why in the roster, which is the list; this paragraph is not. `authentication/` is the one straddle parent that groups rather than indirects, which is why it survived the flattening the other six parent directories did not: a directory holding no `.go` files and exactly one child buys a relationship the child's own name can carry instead, and `mediaregistry`, `rbac`, `shredding` and `searchsync` now carry it at the root. `internal/tiercheck` fails a directory in that shape, so the next one is caught before a tag rather than bought as a `/v15` after one.

**A config that builds a store by dispatching on a provider string is stuck on the domain side.** That is where the boundary was actually crossed — not by the nested stores, which are self-contained. The provider string exists because a second implementation exists, so it belongs with the implementation that created the choice: a config that *takes* a store as a parameter crosses nothing, and one that *builds* one names every package it might build from. primitives-go's `authorization`, `authentication/webauthn` and `authentication/oauth2server` are the worked examples, each split into a primitive `config` and a domain one beside the store. The primitive halves went to primitives-go and the three domain halves stayed here as `rbac/config`, `authentication/webauthnsessions/config` and `authentication/oauth2serverstore/config`, each embedding its counterpart's `Config` with no `env` tag on the embed, so a consumer's environment variables resolve unchanged (`caarlos0/env` reads through an anonymous embedded struct and still composes a nested `envPrefix`; YAML needs `yaml:",inline"`, JSON and TOML promote on their own). Each half's `doc.go`, on both sides of the split, carries the ruling.

**Store + SQL implementation + mock:** A package here owns data, so it defines a `Store` interface, ships one SQL implementation of it across the dialects the README's matrix grants it, and a moq-generated mock beside them. The other shape — an interface with several provider implementations selected by config (`cache.Cache[T]` over Redis and memory, `secrets.SecretSource` over env, GCP and SSM) — is primitives-go's, and a package proposed here that has it is a package proposed in the wrong repository.

**A schema change is a version, never a second schema.** A table that has shipped in a tag is created by `CREATE TABLE IF NOT EXISTS`, so an edit to its `.sql` reaches a fresh install and skips every database that already has the table. A `migrations` package whose tables have not changed since they shipped renders one `ddl.Schema`; the first change it makes turns it into a `ddl.Migrations` — an ordered run of versioned schemas that renders `Statements` and `SQL` over the whole run and splices `Since(N)` for a database already at N — with version 1 byte-for-byte what the first tag shipped. `authentication/signin/refreshtokens/migrations` was the worked example through v14, converted when an in-place edit in v14.1.0 had already stranded every v14.0.0 database and a second was about to strand v14.1.0's: it kept its sequence unexported and exported `Latest`, `StatementsSince` and `SQLSince` beside the old four. A new major may reset a run, and that one and `audit/migrations`' were reset — each is one schema again, the run's final shape, and `internal/collapsedruns` pins that shape to what the frozen v14 run creates; a database on a v14 run reaches its `Latest` before it takes the collapsed schema. A table change is then a new version, and never an edit to one that has shipped — a consumer at version 3 splices from 4 onwards, so editing 2 is a change that reaches a fresh install and no existing deployment. What a package does not do is grow an `UpgradeStatements`/`UpgradeSQL` pair of its own. `webhooks` had one and it was deleted rather than generalized: a second `ddl.Schema` whose precondition is the opposite of the first's is a migration runner written one package at a time, carrying no version a consumer can record against and nothing to order it against the next one. The accessors a package exports once it converts — the `StatementsSince`/`SQLSince` the v14 runs carried — are not that pair: they render `Since` of the one sequence, against a version the consumer does record.

**Config structs:** Each major package has a `config` subpackage using `env:` struct tags and `ValidateWithContext()` via `go-ozzo/ozzo-validation`. Most, but not all, also have `EnsureDefaults()` — packages whose defaults are expressible as `envDefault:` tags use those instead.

Constructors call the validation their config defines, and apply defaults *before* validating: an unset field that has a documented default is not a validation failure, and validating first turns the common case into one. Selecting an implementation is deliberate — an unrecognized provider name returns `platformerrors.ErrUnknownProvider` rather than a working-looking noop. Where a noop is genuinely wanted it has to be named.

**OpenTelemetry throughout:** Every store, transport and worker instruments through primitives-go's `observability`, for traces, metrics and logs.

**Tenancy is a column, not a convention.** A component that stores consumer data stores it for somebody, and that somebody is a `tenancy.Scope` — an opaque owner identifier, deliberately not a `string`, so a scopeless call fails to compile rather than matching everything. `tenancy.Global()` is the scope of data belonging to no tenant; it matches only itself and is stored as the empty identifier, so a single-tenant application passes it everywhere and behaves exactly as it did before — delivered by the store binding it on every write, not by the column tolerating a write that omitted it.

Three obligations, and the third is the one that gets skipped. Scope in the column (`TEXT NOT NULL`, and deliberately no `DEFAULT ''` where the rest of the module's text columns have one — the empty string is `Global()` rather than "unset", so a default hands the global scope to a write that forgot to name one; never encoded into another column's value — a key like `"<accountID>:<eventType>"` scopes by construction and cannot be indexed, filtered, or enumerated as the two facts it is). Scope in the query, binding the `Scope` itself rather than a string derived from it, so an unset scope is a driver error instead of a wider result set. And **no read path that omits it** — not "a scoped variant exists": the caller who reaches for the unscoped one is the caller who has not thought about tenancy. There are two exceptions, and both are narrow. The first is a component's own machinery — a delivery worker draining a queue across every tenant is servicing itself, not answering a consumer read, and those methods say so in their documentation. `webhooks` is the worked example.

The second is **an operator reading across tenants**, because triage across tenants is what an operator console is for. It has one spelling: a separately named `…AcrossScopes` method beside the scoped read, never a `*tenancy.Scope` whose nil widens it — a nil that widens a read is the scopeless call the typing exists to rule out, reachable by losing a value. Where a transport serves one it is its own RPC behind a permission the package declares and grants to nobody. The justification is the operator; that a set of scopes cannot be bound into a paged read on SQLite is why the read is not "these tenants", never why it is wide. It is a reason a method states, not a list a method joins: **the method that reads across scopes says why on itself**, and the store's render test pins which of its statements are unscoped, so the next one fails a test and is argued rather than slipped in. `issuereports`' `TestRender_ScopesEveryStatement` is the worked example; `audit.Reader`'s pair, which no transport serves, is not yet pinned that way.

`dataprivacy` is not yet on this spelling: its `Store.Get`/`List` and the `Service` methods above them still read a nil `*tenancy.Scope` as "every confinement" — a subject's requests wherever they were filed — and are the next conversion rather than a third shape.

**A store write takes a `Tx`; a store read takes an executor.** Every exported store write reads `(ctx context.Context, tx database.Tx, scope tenancy.Scope, ...)`, and every exported store read reads `(ctx context.Context, q database.SQLQueryExecutor, scope tenancy.Scope, ...)`. A `Tx` is producible only by `database.RunInTransaction`, so the write's signature is a compile-time claim that the caller is already inside a transaction — which is the whole point, because a consumer's write almost never travels alone. An audit entry, an outbox event and the row itself are one fact; a store that opens its own transaction is a store whose companions land in a second one, and a refused audit entry leaves a committed row with no provenance. The read takes the *wider* type deliberately: `Tx` satisfies `SQLQueryExecutor`, so one read serves both a caller holding `Client.Reader()` and a caller inside a transaction, and the second sees that transaction's own uncommitted writes. A read narrowed to `Reader()` would be reading a database that does not yet contain the row its caller just wrote.

The scope is an argument even where the write takes a whole entity that already carries one. `comments.Store.CreateComment` reads it off the argument and not off `Comment.Scope`, because a scope derived from a field is exactly the derivation the column rule exists to rule out — it makes "which tenant is this write for" answerable only by reading a struct the caller assembled somewhere else. An entity whose scope disagrees with the argument is refused rather than corrected (`comments.ErrScopeMismatch` is the worked example) and one that names none adopts it, which is the same reading `comments` already takes of a reply that names no target.

One way in, and it is `Client.WithTransaction`. A caller with nothing to join writes `client.WithTransaction(ctx, func(tx database.Tx) error { ... })`. There is deliberately no `database.Atomic(ctx, client, fn)` free function — it would be that method with its receiver moved into an argument, a second exported name for one behavior — and no per-store `WithTransaction` wrapper; `database.RunInTransaction` is the engine beneath the method, not application surface, and the rejection is recorded on `Client.WithTransaction` so it is not re-proposed a store at a time. The package-level `database.WithTransaction(ctx, client, fn, opts...)` is not that alias: it exists to carry `TxOption`s the method cannot take without breaking every implementer, and it is reached for only when one is wanted — `RetryOnConflict`, which re-runs `fn` when the engine kills the transaction to break a deadlock, and which is a claim that `fn` acts only through its `Tx`. `links/database` is the worked example. What a store's constructor still takes a `database.Client` for is therefore per store rather than uniform: not for its writes, which are handed a `Tx`, but for `Reader()` if its reads are also callable outside a transaction, for `Dialect()` if it emits SQL, and for `CurrentTime()` if it stamps rows. A store with none of those obligations takes no `Client` at all. primitives-go's `database/convention_test.go` is the worked example, and pins the read-your-own-writes property the read shape exists for.

**A write takes the caller's `Tx` unless it cannot.** The rule above governs what a *consumer* calls, and it is left in one of two ways. Neither is a list a store joins by resembling a member; each is a reason a store states, and both carry the same obligation — **the method that takes no `Tx` says why on itself**, because the method is where a reader meets the omission.

The first is **a component's own machinery**. A worker draining a queue on a timer is the component servicing itself, and its writes take no executor at all — they run on the handle the store was built with, which is what those stores still take a `database.Client` for. The reason has to be that the protocol's correctness depends on committing independently of the outside world being touched: `metering`'s flush and `webhooks`' delivery queue were decided together on exactly that, since a caller supplying a transaction would be choosing when the claim commits — the one thing neither protocol can let them choose — and a lease held open for the length of somebody else's transaction is work nobody else may claim and this worker may never do. `dataprivacy`'s worker transitions take it for the same reason: a key shredded or an export deleted is gone whatever a caller's transaction does next, so the record of it cannot be something that caller rolls back. It is the same carve-out tenancy already makes for machinery, and the same narrowness: a worker servicing the component, not any method a component finds convenient to keep to itself.

The second is **a write that may not share the caller's database or transaction**. `shredding`'s keys table may be pointed at a different database with shorter retention, because a keys table backed up alongside the data it protects hands everything back the moment anybody restores a snapshot — and a store that may not be on the caller's database cannot take the caller's `Tx` at all. `workqueue.Queue.Enqueue` batches its callers' writes into one commit of its own. `links` is keyed by the digest of a token minted by one process and redeemed by another, with no transaction spanning them. `rbac`'s writes are seed-time, run by whatever migrates and bootstraps a deployment, which hands over a plain `Client.Writer()` as often as a transaction — so they take a `database.SQLQueryExecutor`, each says on itself that a role's rewrite is atomic only inside `Client.WithTransaction`, and `rbac.Config` carries the `Dialect` an executor has none of. `passkeys`' `FinishLogin` and `FinishRegistration` are the protocol's case: the sign count must survive the caller rolling back the token it mints next, and verifying an attestation spends a challenge on a connection of its own, which a caller's transaction held open around it would leave waiting forever under SQLite's single writer.

Those are examples, not a roster: the code is the authority on which methods take which shape, and each one's documentation is where the reason is kept.

`sessions` is outside the rule rather than an exception to it, and its `doc.go` says so: it is the one store here whose records may not be in a SQL database at all — `sessions/cache` runs on any `cache.Cache` — so a `database.Tx` is a handle it would have nothing to do with, and a signature taking one would promise an atomicity the redis backend cannot provide. What that costs a caller, and the ordering that makes the cost survivable, is stated there rather than left to be discovered.

What the carve-out never covers is a per-store `WithTransaction`. `operations` lost its and `saga` lost its, so no store in this module ships one and the rule above is true of the tree rather than aspirational — a component's machinery that needs a transaction takes a `database.Client` and opens one, which is what `saga.NewRunner` and `saga.NewWorker` take theirs for.

**Error handling:** Uses `cockroachdb/errors` for rich error context. Platform-level sentinels are defined in primitives-go's `errors`, conventionally imported as `platformerrors`.

Transport mappings split by tier, and the split is now a module boundary. primitives-go's `errors/http` and `errors/grpc` map the primitives — `database`, `circuitbreaking`, `ratelimiting`, `idempotency`, `requestsigning`, the two search indexes, the `platformerrors` sentinels — and import those packages, so nothing in them may import `errors/http` or `errors/grpc` back. Everything built on top maps itself: every package `internal/sentinelmatrix`'s `Packages` names exports an `HTTPMapper` and a `GRPCMapper` beside its sentinels and imports the two transport packages. The roster is there rather than here because it is checked against those packages' own source in both directions; a list written out in prose is checked against nothing, which is how this sentence came to name eight of fifteen. A sentinel whose own wording is meant for the person reading it goes to `grpcerrors.RegisterClientSafeSentinels` as well, or gRPC sends the code's name instead. A sentinel a client must *branch* on rather than display goes to `grpcerrors.RegisterClientSafeReasons` on top of that, which carries a stable `UPPER_SNAKE_CASE` identifier in a `google.rpc.ErrorInfo` detail — the third channel, and the only one that is both client-safe and machine-readable, since the message is prose a consumer may reword and the encoded details are the peer's and get stripped at a client-facing edge. A reason is as much a disclosure as a message, so a package may not name a refusal it will not say out loud: every reasons list is a subset of that package's `ClientSafeSentinels`, and within a package that declares one the two are the same list. `authentication/signin` is the worked example and so far the only one.

**The domain tier registers at the composition root, in one call.** `errormappers.Register()` installs every pair, plus every `ClientSafeSentinels` list and every `ClientSafeReasons` list — `internal/sentinelmatrix`'s `ClientSafePackages` and `ClientSafeReasonPackages` are those second and third rosters, checked against source the same way, and `errormappers`' own tests walk them rather than naming packages of their own; `service.Register` calls it for a service built from a `service.Config` and a service assembled by hand calls it itself, next to the mappers it declares for its own sentinels. It lives outside `service` so that a consumer wiring three packages by hand does not import the whole config tree to get it, and it registers unconditionally — an unused mapper is one comparison against a sentinel the process cannot produce, and the expensive direction to be wrong in is a 500 for an error somebody took the trouble to give a status. No `init()` — a mapper that installs itself by being linked in is a side effect a consumer cannot opt out of. `operations/http.New` is the single exception, registering its own HTTP mapper because it was the only surface in the module that both answered through `errors/http` and belonged to a package on that list; `links` ships no transport, `sessions/http` never writes an error response, and every gRPC surface in the module answers through `errors/grpc` rather than `errors/http`. Nothing has followed the exception since. `dataprivacy/http` is a second surface that both answers through `errors/http` and belongs to a package on that list, and it registers nothing; no gRPC surface follows the exception onto its own side either. One door stays one door, and each surface's documentation names the call a consumer owes instead.

`internal/sentinelmatrix` is the roster: every exported `Err` in the packages it names is recorded as `mapped`, `platform` (it wraps a platform sentinel) or `unhandled` (a 500 is the honest answer), checked against the packages' own source in both directions and against what the mappers actually do. A sentinel added later is in none of the three and fails there rather than as `codes.Unknown` in a consumer.

**Options vs. config seams:** Constructors take `logger`/`tracerProvider`/`metricsProvider` as `WithX` options, never positionally — the `config` subpackages included. A config subpackage constructor reads `ctx, cfg, deps..., opts ...Option`, where `deps` are the things it genuinely cannot build (a `database.Client`, an `*http.Client`, a handler) and everything optional is an option.

Each config subpackage declares its own `Option` type, mirroring the leaf packages, with `WithLogger`/`WithTracerProvider`/`WithMetricsProvider` and a `WithPillars(*observability.Pillars)` that supplies all three at once. Options apply in order, so `WithPillars(p)` followed by `WithMetricsProvider(nil)` leaves that one component unmetered. Absent means noop: every constructor resolves what it was not given through `logging.EnsureLogger` / `tracing.EnsureTracerProvider` / `metrics.EnsureMetricsProvider`, so a caller that wants no observability names none of it. primitives-go's four pillar subpackages (`observability/{logging,metrics,tracing,profiling}/config`) have no `WithPillars` and cannot: `observability` imports them to build a `Pillars`.

Go allows one variadic per function, and that slot belongs to the config package's own `Option`. A constructor that also passes options through to what it builds exposes them as `WithXOptions(...)` on that same type — `auditcfg.WithRecorderOptions`, `meteringcfg.WithRecorderOptions` — which is also how one wiring site carries options for whichever of several components it builds.

`do.Provide` registrations resolve observability through `observability.InvokePillars(i)` rather than `do.MustInvoke`, so a container that registers none still wires up. It distinguishes "nobody registered one" (absent, fine) from "the registered one failed to build" (an error), so a misconfigured exporter surfaces instead of degrading to a noop that looks configured.

That registration leaves its type argument inferred — `do.Provide(i, func(i do.Injector) (database.Client, error) {...})`, not `do.Provide[database.Client](i, ...)` — because Go derives it from the provider function's return type, where it is already spelled once. Note that this one is convention only: gopls' `infertypeargs` analyzer flags the explicit form, but golangci-lint ships no equivalent, so `make lint` cannot enforce it and a re-introduced type argument will surface in review or an editor rather than in CI.

`do.ProvideValue` is the opposite case, and the contrast is why the rule is not a blanket "never write a type argument". There inference keys the registration on the value's *concrete* type, so `[T]` is load-bearing wherever the key should be something else — registering a concrete under an interface key, or a typed nil, as in `do.ProvideValue[metrics.Provider](i, nil)`. Omit it only when the value's own type is the key, as in `do.ProvideValue(i, cfg)`.

**A constructor returns its own concrete type** — `webhooks.NewSQLStore` returns `*webhooks.SQLStore`, and in primitives-go `memory.NewInMemoryCache` returns `*memory.Cache[T]` and `postgres.NewDatabaseClient` returns `*postgres.Client` — never the interface it satisfies. Returning the interface is a lossy narrowing at the one point where the caller knows most: they picked this provider, and the interface hands back the union of every provider's failure modes and capabilities in exchange. A caller built on `*memory.Cache[T]` writes no `cache.ErrUnavailable` branch, because that cache has no network to lose; a caller built on `*postgres.Client` reads the native pgx pools off the value, without asserting for `PgxAccess`. A `var _ Iface = (*Impl)(nil)` next to the type keeps conformance a compile-time fact.

This holds for an implementation living beside the interface it satisfies, not only for one in a provider subpackage, which is the shape almost every store here has: `metering.NewSQLStore` returns `*metering.SQLStore`, `shredding.NewKeys` returns `*shredding.KeyManager`. What it does not reach is an interface *method* that returns the interface — `logging.Logger.WithName` hands back a `logging.Logger` because that is what the interface says, so `zap.Logger.SetLevel` is reachable from what `NewZapLogger` returned and not from what `WithName` derived from it. Where that matters, the constructor's doc says so.

The consequence lands on whoever narrows back to the interface, which is mostly the `config` subpackages. `return memory.NewInMemoryCache[T](...)` from a function returning `(cache.Cache[T], error)` converts a nil `*memory.Cache[T]` into a **non-nil** `cache.Cache[T]` on the error path, so a caller testing the result against nil finds a value that panics on first use. Build the provider into a variable and return it only once its error is known to be nil. This applies wherever a concrete-returning constructor feeds an interface-returning one, `do.Provide` blocks included; a constructor that cannot fail (the noops) needs no such care.

There is one deliberate exception outside the config subpackages: `observability.NewObserver(name, logger, tracerProvider)` is positional everywhere. It is the repo-wide DI seam every package's constructor funnels its options into, called once per constructor and never by consumers, and giving it options of its own would mean every package threading options through to build the thing that consumes its options.

Every package uses `WithTracerProvider(tracing.Provider)` — never a ready-made `tracing.Tracer`, which would let a span's instrumentation scope come from the caller instead of the component. `Option` types are **not** parameterized on their package's generic type, even in generic packages (`sessions`, `timers`, and primitives-go's `cache` and `idempotency`): Go cannot infer a type argument from a call's result type, so an `Option[T]` forces every call site to spell `T` out forever. Options that genuinely need the type parameter (`WithCodec`, `WithRecordable`, `WithTransform`, `WithObserver`, `WithKeyOrder`) stay generic but infer it from their argument, and the constructor type-asserts and reports a mismatch.

**Extract what can be got wrong twice, not what is merely written twice.** A
second copy of a naming convention, a precision narrowing, a clock read, or a
SQLSTATE list can be *wrong* — it can drift from the first and nothing will say
so — and those get one home. Most of those homes are primitives-go's, and a
store here reaches for them rather than re-deriving one:
`observability/metrics.OperationSet` and `observability.Operation.Time` for the
instrument trio and its timing, `database/postgres/pgretry` for the Postgres
write-retry loop, `database/sqlguard` for the guarded write, `database.ScanAll`
for the rows drain, `retry.Full`/`retry.Equal` for the jitter strategies,
`email.FormatAddress` for the RFC-5322 escaping.

A second copy of a *shape* cannot be wrong that way, and primitives-go's
`llm/doc.go` carries the long form of when to leave one alone. The judgment
this module makes most often is the same one in its own idiom: two stores'
`internal/queries` packages render statements against two different schemas, so
the shape they share is the corpus's and the lines that differ are the ones a
reader opened the file for. The test is whether the copies face the same seam.

## Testing

- **`stretchr/testify` is banned in its entirety** (`assert`, `require`, and `mock`).
  The `depguard` linter enforces this — see `.golangci.yml`. Do not reintroduce
  any testify import.
  - Non-fatal assertions: `github.com/shoenig/test` (package `test`).
    `test.EqOp` for comparable types, `test.Eq` for slices/maps/deep comparison.
    Length/contains helpers have FLIPPED argument order: `test.SliceLen(t, n, slice)`.
  - Fatal assertions: `github.com/shoenig/test/must` (package `must`).
    Same function names as `test`.
  - Mocks: `matryer/moq`, generated from interfaces. See any `<pkg>/mock/doc.go`
    for the `//go:generate` directive pattern (e.g. `comments/mock/doc.go`).
- Tests call `t.Parallel()` by default
- Container-backed tests use `testcontainers-go`, live in-package (typically `containers_test.go`),
  and gate on `RUN_CONTAINER_TESTS=true` — they skip otherwise. Stand containers up through the
  primitives-go `testutils/containers` helpers (`pgtest`, `mysqltest`, `redistest`), not raw testcontainers calls.
- `make test` runs container tests by default and therefore needs a Docker daemon;
  `.scripts/test.sh false` runs the suite without them
- `make test` runs every package (`./...`)
- Test command: `CGO_ENABLED=1 RUN_CONTAINER_TESTS=<true|false> go test -shuffle=on -race -vet=all -failfast`

## Code tours

`.tours/` holds guided tours of this code, walked with [Docent](https://github.com/primandproper/docent). Keeping them
true is part of changing the code:

- If your change edits code a tour points at, or makes a tour's prose untrue, update the tour in the same PR.
- `make lint_tours` names the steps whose code changed. Code that only moved passes. It can't see prose made wrong by
  a change elsewhere, so look for that yourself: `rg <name> .tours` for whatever you renamed or removed.
- For each step it names, read the step and fix what's no longer true, then run
  `docent stamp --working-tree <tour>`. Never stamp without reading: the stamp says the step is still right.
- `docent guide` is the authoring guide. New code doesn't need a new tour unless one is asked for.

## Linting

- Linters enabled via `.golangci.yml` (golangci-lint v2 format)
- Formatters: `gci` and `gofmt` (configured in the `formatters:` section)
- Notable strictness: `errcheck`, `errorlint`, `gosec`, `forcetypeassert`, `unconvert`, `unparam`
- Many linters relaxed for `_test.go` files (gosec, goconst, forcetypeassert, unparam, etc.)
