package service

import (
	"slices"

	auditcfg "github.com/primandproper/platform-go/v16/audit/config"
	oauth2clientscfg "github.com/primandproper/platform-go/v16/authentication/oauth2clients/config"
	oauth2serverstorecfg "github.com/primandproper/platform-go/v16/authentication/oauth2serverstore/config"
	passkeyscfg "github.com/primandproper/platform-go/v16/authentication/passkeys/config"
	passwordresetcfg "github.com/primandproper/platform-go/v16/authentication/passwordreset/config"
	signincfg "github.com/primandproper/platform-go/v16/authentication/signin/config"
	webauthnsessionscfg "github.com/primandproper/platform-go/v16/authentication/webauthnsessions/config"
	billingcfg "github.com/primandproper/platform-go/v16/billing/config"
	commentscfg "github.com/primandproper/platform-go/v16/comments/config"
	dataprivacycfg "github.com/primandproper/platform-go/v16/dataprivacy/config"
	entitlementscfg "github.com/primandproper/platform-go/v16/entitlements/config"
	"github.com/primandproper/platform-go/v16/errormappers"
	identitycfg "github.com/primandproper/platform-go/v16/identity/config"
	issuereportscfg "github.com/primandproper/platform-go/v16/issuereports/config"
	linkscfg "github.com/primandproper/platform-go/v16/links/config"
	mediaregistrycfg "github.com/primandproper/platform-go/v16/mediaregistry/config"
	meteringcfg "github.com/primandproper/platform-go/v16/metering/config"
	notificationscfg "github.com/primandproper/platform-go/v16/notifications/config"
	operationscfg "github.com/primandproper/platform-go/v16/operations/config"
	outboxcfg "github.com/primandproper/platform-go/v16/outbox/config"
	rbaccfg "github.com/primandproper/platform-go/v16/rbac/config"
	recordingcfg "github.com/primandproper/platform-go/v16/recording/config"
	retentioncfg "github.com/primandproper/platform-go/v16/retention/config"
	sagacfg "github.com/primandproper/platform-go/v16/saga/config"
	settingscfg "github.com/primandproper/platform-go/v16/settings/config"
	shreddingcfg "github.com/primandproper/platform-go/v16/shredding/config"
	waitlistscfg "github.com/primandproper/platform-go/v16/waitlists/config"
	webhookscfg "github.com/primandproper/platform-go/v16/webhooks/config"

	analyticscfg "github.com/primandproper/primitives-go/v3/analytics/config"
	oauth2servercfg "github.com/primandproper/primitives-go/v3/authentication/oauth2server/config"
	"github.com/primandproper/primitives-go/v3/authentication/tokens"
	tokenscfg "github.com/primandproper/primitives-go/v3/authentication/tokens/config"
	webauthncfg "github.com/primandproper/primitives-go/v3/authentication/webauthn/config"
	capitalismcfg "github.com/primandproper/primitives-go/v3/capitalism/config"
	circuitbreakingcfg "github.com/primandproper/primitives-go/v3/circuitbreaking/config"
	partitionedcfg "github.com/primandproper/primitives-go/v3/circuitbreaking/partitioned/config"
	cookiescfg "github.com/primandproper/primitives-go/v3/cookies/config"
	encryptioncfg "github.com/primandproper/primitives-go/v3/cryptography/encryption/config"
	databasecfg "github.com/primandproper/primitives-go/v3/database/config"
	distributedlockcfg "github.com/primandproper/primitives-go/v3/distributedlock/config"
	emailcfg "github.com/primandproper/primitives-go/v3/email/config"
	embeddingscfg "github.com/primandproper/primitives-go/v3/embeddings/config"
	"github.com/primandproper/primitives-go/v3/encoding"
	eventstreamcfg "github.com/primandproper/primitives-go/v3/eventstream/config"
	featureflagscfg "github.com/primandproper/primitives-go/v3/featureflags/config"
	"github.com/primandproper/primitives-go/v3/httpclient"
	jobscfg "github.com/primandproper/primitives-go/v3/jobs/config"
	llmcfg "github.com/primandproper/primitives-go/v3/llm/config"
	messagequeuecfg "github.com/primandproper/primitives-go/v3/messagequeue/config"
	asyncnotifcfg "github.com/primandproper/primitives-go/v3/notifications/async/config"
	mobilenotifcfg "github.com/primandproper/primitives-go/v3/notifications/mobile/config"
	"github.com/primandproper/primitives-go/v3/observability"
	loggingcfg "github.com/primandproper/primitives-go/v3/observability/logging/config"
	metricscfg "github.com/primandproper/primitives-go/v3/observability/metrics/config"
	profilingcfg "github.com/primandproper/primitives-go/v3/observability/profiling/config"
	tracingcfg "github.com/primandproper/primitives-go/v3/observability/tracing/config"
	ratelimitingcfg "github.com/primandproper/primitives-go/v3/ratelimiting/config"
	retrycfg "github.com/primandproper/primitives-go/v3/retry/config"
	routingcfg "github.com/primandproper/primitives-go/v3/routing/config"
	secretscfg "github.com/primandproper/primitives-go/v3/secrets/config"
	grpcserver "github.com/primandproper/primitives-go/v3/server/grpc"
	httpserver "github.com/primandproper/primitives-go/v3/server/http"
	uploadscfg "github.com/primandproper/primitives-go/v3/uploads/config"
	"github.com/primandproper/primitives-go/v3/uploads/objectstorage"
	inboundcfg "github.com/primandproper/primitives-go/v3/webhooks/inbound/config"

	"github.com/samber/do/v2"
)

// Register walks cfg and registers every subsystem it names with i.
//
// A non-nil sub-config is registered with the injector alongside its package's
// Register* bridges; a nil one contributes nothing, so invoking what it would
// have built reports absence rather than handing back a default that looks
// configured. Nothing here decides anything the config does not already say.
//
// Registration is lazy — do.Provide stores a constructor and runs it on first
// invoke — so registering a subsystem costs nothing until something asks for
// it, and a subsystem whose application-supplied dependencies are missing fails
// at that invoke rather than here. For a service built through New, that invoke
// is at startup: Register records what it registered and New builds all of it,
// which is what makes a misconfigured store a boot failure rather than a
// healthy-looking process that fails on its first request.
//
// The caller registers two things before anything is invoked:
//
//   - a context.Context, which nearly every constructor takes and which the
//     caller owns because it owns the service's lifetime;
//   - the application's own types — the registries, catalogs, handlers,
//     resolvers, and policies this package will never define. Each package's
//     Register* documents the ones it needs.
//
// cfg itself is registered too, so an application hook can read the
// configuration the service booted with off the same injector.
//
// Register does not validate. Call cfg.ValidateWithContext first: it is what
// releases the sub-configs `env:",init"` allocated and nobody filled in, and
// until it has run every subsystem is present.
func Register(i do.Injector, cfg *Config) {
	before := providedNames(i)

	do.ProvideValue(i, cfg)

	registerObservability(i, cfg)
	registerInfrastructure(i, cfg)
	registerPlatformServices(i, cfg)
	registerDurableWorkflows(i, cfg)
	registerHealth(i)
	registerServers(i, cfg)
	registerErrorMappers()

	do.ProvideValue(i, registrations{names: providedSince(i, before)})
}

// registrations is what one Register call added to an injector: the names of
// the services it registered, in a stable order.
//
// It is how New builds everything the config named without a roster of its own.
// What Register registered is a fact the walk above has and nothing else does —
// fifty-odd names spread across two modules' config subpackages, several of
// which register more than one key — so a second list written out beside New
// would be a copy kept in step by whoever remembered, and the thing it would
// silently omit is exactly the store whose provider string was a typo.
//
// The names rather than the services, because registration is lazy and there is
// nothing built yet to hold; and the names alone, because do.InvokeNamed[any]
// builds one from its name and New wants nothing else from it.
//
// The delta rather than everything the injector holds. The caller registers the
// context and the application's own types before this runs, and those are the
// caller's to build when the caller wants them — a composition root that
// eagerly instantiated whatever it found would be deciding that for them.
type registrations struct {
	names []string
}

// providedNames is the set of service names i can already resolve.
func providedNames(i do.Injector) map[string]struct{} {
	described := i.ListProvidedServices()

	names := make(map[string]struct{}, len(described))
	for idx := range described {
		names[described[idx].Service] = struct{}{}
	}

	return names
}

// providedSince returns the names i gained that before did not hold, sorted.
//
// Sorted because do lists a scope's services in map order, and a startup that
// stops at the first failure has to stop at the same one every time: two
// misconfigured subsystems that reported whichever lost the race would be a
// process whose error message changes between restarts.
func providedSince(i do.Injector, before map[string]struct{}) []string {
	described := i.ListProvidedServices()

	var names []string

	for idx := range described {
		if _, had := before[described[idx].Service]; !had {
			names = append(names, described[idx].Service)
		}
	}

	slices.Sort(names)

	return names
}

// registerErrorMappers installs the transport mappings for this module's domain
// tier, which are not do registrations and take no injector.
//
// errors/http and errors/grpc are primitives and map only primitives, so a
// domain's sentinels reach a client as a considered status because somebody
// registered that domain's mapper. errormappers.Register is that somebody for a
// service built from a Config, and the same one call a service assembled by hand
// makes: the list of which packages declare mappers lives there, in a package
// importing those domains and the two registries, so it is not written out a
// second time here where it could drift.
//
// Unconditional, including for a service whose Config names no DataPrivacy and
// no Operations. That is the resolution of a split this function used to be on
// both sides of — links and sessions registered for every service, dataprivacy
// and operations only inside their config blocks — and the argument that decided
// it is the one the unconditional half already made: an unused mapper costs one
// comparison against a sentinel the service cannot produce, and the expensive
// direction to be wrong in is an operation answering 500 because a config field
// was nil at the moment the mappers were installed.
//
// It takes no injector because the two registries are process-global — an error
// is mapped by whatever is linked into the binary, not by whichever container
// resolved the handler — so a second Register call adds a second copy of each
// mapper, which answers identically and is never reached, since the first match
// wins.
func registerErrorMappers() {
	errormappers.Register()
}

// registerObservability registers all four pillars unconditionally, matching
// Config.Observability being a value: a pillar naming no provider builds its
// own noop, so there is no absence to represent by leaving it out.
func registerObservability(i do.Injector, cfg *Config) {
	do.ProvideValue(i, &cfg.Observability)
	observability.RegisterO11yConfigs(i)

	loggingcfg.RegisterLogger(i)
	tracingcfg.RegisterTracerProvider(i)
	metricscfg.RegisterMetricsProvider(i)
	profilingcfg.RegisterProfilingProvider(i)
}

// registerInfrastructure registers the clients and transports the rest of a
// service is built on.
func registerInfrastructure(i do.Injector, cfg *Config) {
	if cfg.Database != nil {
		do.ProvideValue(i, cfg.Database)
		databasecfg.RegisterDatabase(i)
	}

	if cfg.MessageQueue != nil {
		do.ProvideValue(i, cfg.MessageQueue)
		messagequeuecfg.RegisterMessageQueue(i)
	}

	if cfg.HTTPClient != nil {
		do.ProvideValue(i, cfg.HTTPClient)
		httpclient.RegisterHTTPClient(i)
	}

	if cfg.Secrets != nil {
		do.ProvideValue(i, cfg.Secrets)
		secretscfg.RegisterSecretSource(i)
	}

	if cfg.Uploads != nil {
		do.ProvideValue(i, cfg.Uploads)
		uploadscfg.RegisterStorageConfig(i)
		objectstorage.RegisterUploadManager(i)
	}

	if cfg.DistributedLock != nil {
		do.ProvideValue(i, cfg.DistributedLock)
		distributedlockcfg.RegisterLocker(i)
		distributedlockcfg.RegisterScopedLocker(i)
	}

	if cfg.CircuitBreaking != nil {
		do.ProvideValue(i, cfg.CircuitBreaking)
		circuitbreakingcfg.RegisterCircuitBreaker(i)
	}

	if cfg.KeyedCircuitBreaking != nil {
		do.ProvideValue(i, cfg.KeyedCircuitBreaking)
		partitionedcfg.RegisterKeyedCircuitBreaker(i)
	}

	if cfg.RateLimiting != nil {
		do.ProvideValue(i, cfg.RateLimiting)
		ratelimitingcfg.RegisterRateLimiter(i)
	}

	if cfg.Retry != nil {
		do.ProvideValue(i, cfg.Retry)
		retrycfg.RegisterPolicy(i)
	}
}

// registerPlatformServices registers the request-path capabilities: identity,
// money, messaging, and the third-party providers behind them.
func registerPlatformServices(i do.Injector, cfg *Config) {
	if cfg.Analytics != nil {
		do.ProvideValue(i, cfg.Analytics)
		analyticscfg.RegisterEventReporter(i)
	}

	if cfg.Authorization != nil {
		do.ProvideValue(i, cfg.Authorization)
		rbaccfg.RegisterPolicyResolver(i)
	}

	if cfg.Capitalism != nil {
		do.ProvideValue(i, cfg.Capitalism)
		capitalismcfg.RegisterPaymentManager(i)
		capitalismcfg.RegisterWebhookHandler(i)
		capitalismcfg.RegisterUsageReporter(i)
	}

	// The billing store is registered here and its two seams are not. The
	// entitlements PlanSource in billing/plans takes a function saying which
	// reported statuses leave an account entitled, and billing/privacy's
	// collector takes a mapping from a person to the accounts they are billed
	// under; both are judgements a deployment makes, and no environment variable
	// can express either.
	if cfg.Billing != nil {
		do.ProvideValue(i, cfg.Billing)
		billingcfg.RegisterStore(i)
	}

	// The store only, and it resolves a comments.Targets the application
	// registers. Which kinds of thing accept comments is a declaration in Go —
	// each type optionally carrying a function that reads the application's own
	// tables to say whether one is there — and no environment variable can
	// express a function. comments/privacy's collector and eraser are the
	// service's to register too, for the reason every registry in this file is:
	// they need a mapping from a person to the tenants they belong to.
	//
	// privacyadapters.Register is where that registration is made, for this
	// store and for the others this file wires. It takes the resolvers,
	// which is the whole of why it is not called from here.
	if cfg.Comments != nil {
		do.ProvideValue(i, cfg.Comments)
		commentscfg.RegisterStore(i)
	}

	if cfg.Cookies != nil {
		do.ProvideValue(i, cfg.Cookies)
		cookiescfg.RegisterCookieManager(i)
	}

	if cfg.Email != nil {
		do.ProvideValue(i, cfg.Email)
		emailcfg.RegisterEmailer(i)
	}

	if cfg.Embeddings != nil {
		do.ProvideValue(i, cfg.Embeddings)
		embeddingscfg.RegisterEmbedder(i)
	}

	if cfg.Encryption != nil {
		do.ProvideValue(i, cfg.Encryption)
		encryptioncfg.RegisterEncryptorDecryptor(i)
	}

	// All three bridges, on the same reading of presence the rest of this walk
	// makes: the config names one entitlements tier, and a deployment that
	// wrote out its plans wants the answers rather than the table they are
	// kept in. Each resolves something this package will never define — the
	// []entitlements.Feature the application declares in Go, the
	// entitlements.PlanSource saying which account is on which plan, and for
	// the quota source the *metering.Registry — and each reports the missing one
	// at the invoke rather than here, which is the lazy reading the comments
	// store's Targets already gets.
	//
	// The quota source is registered under its own concrete type and not as a
	// metering.QuotaSource, which is what keeps a metering enforcer elsewhere in
	// the container enforcing what it was built to enforce. A deployment that
	// wants the catalog's limits to be the enforced ones says so in one
	// do.Provide of its own; entitlementscfg.RegisterQuotaSource carries it.
	if cfg.Entitlements != nil {
		do.ProvideValue(i, cfg.Entitlements)
		entitlementscfg.RegisterCatalog(i)
		entitlementscfg.RegisterChecker(i)
		entitlementscfg.RegisterQuotaSource(i)
	}

	// Both registrations resolve the container's database.Client, which is to
	// say the keys land in the same database as the data they protect unless
	// the application arranges otherwise. That is the one thing about
	// crypto-shredding that cannot be fixed later — see the shredding package
	// documentation — so a deployment that means it registers a
	// shredding.Store of its own instead of letting this build one.
	//
	// An encryption.KeyWrapper is required and is not built from configuration:
	// which KMS wraps the root key is Go wiring, the same way the Keyset above
	// is.
	if cfg.Shredding != nil {
		do.ProvideValue(i, cfg.Shredding)
		shreddingcfg.RegisterStore(i)
		shreddingcfg.RegisterKeys(i)
	}

	if cfg.EventStream != nil {
		do.ProvideValue(i, cfg.EventStream)
		eventstreamcfg.RegisterEventStreamUpgrader(i)
		eventstreamcfg.RegisterBidirectionalEventStreamUpgrader(i)
	}

	if cfg.FeatureFlags != nil {
		do.ProvideValue(i, cfg.FeatureFlags)
		featureflagscfg.RegisterFeatureFlagManager(i)
	}

	if cfg.Identity != nil {
		do.ProvideValue(i, cfg.Identity)
		identitycfg.RegisterStore(i)
	}

	// The store and the service both, because the reset surface mounts over the
	// service and every setting either reads is a number. What is not a number
	// is the application's: the passwordreset.Mailer that delivers a link and
	// the authentication.Authenticator sign-in hashes with, which
	// RegisterService resolves as required rather than defaulting — see
	// passwordresetcfg for why a default authenticator is the wrong kindness.
	// A signin.PasswordPolicy the application registers is resolved here as
	// well as by the SignIn block, so one registration governs both doors.
	// Its directory is the identity.Store the block above registers, so the
	// block needs Identity beside it; a container missing any of the three fails
	// at boot naming it.
	//
	// A container that also registers a passwordreset.Store or a
	// *passwordreset.Service by hand — which was the only way to mount the
	// surface before this block existed — holds two providers under one key, and
	// samber/do panics on the second registration. Configure the block or keep
	// the hand registration, not both.
	if cfg.PasswordReset != nil {
		do.ProvideValue(i, cfg.PasswordReset)
		passwordresetcfg.RegisterStore(i)
		passwordresetcfg.RegisterService(i)
		passwordresetcfg.RegisterJobs(i)
	}

	// The store only. issuereports/privacy's collector and eraser need a mapping
	// from a person to the tenants they belong to, which no environment variable
	// can express, so a service that wants its issue reports in its subject
	// access requests registers those two itself against this store.
	if cfg.IssueReports != nil {
		do.ProvideValue(i, cfg.IssueReports)
		issuereportscfg.RegisterStore(i)
	}

	// The verifier and the receiver, which are two registrations rather than one
	// for the reason inboundcfg gives: a consumer on the far end of the topic
	// re-verifying a Delivery it took off the queue has no receiver and no
	// router to reach one through. The receiver needs a
	// messagequeue.PublisherProvider and says so; a service that configured
	// inbound webhooks and no queue hears about it at the invoke.
	if cfg.InboundWebhooks != nil {
		do.ProvideValue(i, cfg.InboundWebhooks)
		inboundcfg.RegisterVerifier(i)
		inboundcfg.RegisterReceiver(i)
	}

	// The minter, and the sweeper that comes with it: LINKS_SWEEP_INTERVAL is a
	// knob on this config, so it has to reach something a process runs, and an
	// absent one is the default rather than an absence — a table that keeps a
	// row for every link ever minted is the failure mode of leaving it out. A
	// deployment sweeping from a scheduler instead sets it to zero.
	//
	// The action registry is not registered here and cannot be. Where a
	// magic-login link points and how long it lives is a security policy
	// written in a file somebody reviews, which is why linkscfg.Config.Actions
	// carries no env tag; a deployment declaring actions in code passes them
	// through linkscfg.WithMinterOptions at a wiring site of its own.
	if cfg.Links != nil {
		do.ProvideValue(i, cfg.Links)
		linkscfg.RegisterMinter(i)
	}

	// The registry table only. Which bucket the bytes went to is the Uploads
	// block's question, and keeping the two apart is the separation the registry
	// itself rests on: a service registering objects somebody else stored
	// configures this and no storage at all. mediaregistry/privacy's collector
	// and eraser are the service's to register too, for the reason every
	// registry in this file is: they need a mapping from a person to the tenants
	// they belong to.
	if cfg.MediaRegistry != nil {
		do.ProvideValue(i, cfg.MediaRegistry)
		mediaregistrycfg.RegisterStore(i)
	}

	if cfg.LLM != nil {
		do.ProvideValue(i, cfg.LLM)
		llmcfg.RegisterLLMProvider(i)
	}

	if cfg.AsyncNotifications != nil {
		do.ProvideValue(i, cfg.AsyncNotifications)
		asyncnotifcfg.RegisterAsyncNotifier(i)
	}

	// Before the push sender, because the two are the ends of one loop. The
	// store registers a notifications.Registry, RegisterPushSender resolves one
	// optionally, and a sender that finds it deletes the device row a provider
	// has told it is dead instead of addressing the same handset tomorrow. The
	// ordering is documentation rather than mechanism — do resolves lazily, so
	// the loop closes whichever of the two is registered second — but the two
	// belong next to each other for the same reason they close it.
	if cfg.Notifications != nil {
		do.ProvideValue(i, cfg.Notifications)
		notificationscfg.RegisterStore(i)
	}

	if cfg.MobileNotifications != nil {
		do.ProvideValue(i, cfg.MobileNotifications)
		mobilenotifcfg.RegisterPushSender(i)
	}

	// The store and the service both, because the registry's surface mounts over
	// the pair and a table prefix is all either of them needs from the
	// environment. oauth2clients.Hooks is resolved the way every package's is,
	// which is recordingcfg.InvokeHooks' order. oauth2clients/privacy's collector and eraser are the service's
	// to register, for the reason every registry in this file is: they need a
	// mapping from a person to the tenants they belong to.
	//
	// A container that also registers an oauth2clients.Store or an
	// *oauth2clients.Service by hand — which was the only way to mount the
	// surface before this block existed — holds two providers under one key, and
	// samber/do panics on the second registration. Configure the block or keep
	// the hand registration, not both.
	if cfg.OAuth2Clients != nil {
		do.ProvideValue(i, cfg.OAuth2Clients)
		oauth2clientscfg.RegisterStore(i)
		oauth2clientscfg.RegisterService(i)
	}

	// The store from this module's half and the server from primitives-go's, and
	// that pairing is the whole of the decision. Both halves ship a bridge for
	// each, and the two stores provide the same key, so a container that called
	// both of this package's registrations would hold two — the one under
	// oauth2server.Store and the one the server built privately — with only the
	// second issuing codes. oauth2servercfg.RegisterServer resolves the store
	// instead of building one, so registering the selecting half's store and the
	// primitive's server over it leaves one store and one thing reading it.
	//
	// That is why the embedded half is registered too. The provider string lives
	// with the implementation that created the choice, so a deployment's
	// OAUTH2_SERVER_* variables land on this module's Config — and the
	// primitive's registration reads a *oauth2servercfg.Config, which is the
	// struct embedded inside it. One config, two keys, no second copy of
	// anything.
	//
	// The oauth2server.SubjectAuthenticator the server resolves is the
	// application's, because how a deployment identifies a human is not
	// something an environment variable says. A container that registered none
	// fails at the invoke rather than issuing authorization codes to whoever
	// asks — and RegisterTransports invokes it, to mount the server's routes,
	// so for a service that mounts its surfaces that is the startup.
	if cfg.OAuth2Server != nil {
		do.ProvideValue(i, cfg.OAuth2Server)
		do.ProvideValue(i, &cfg.OAuth2Server.Config)
		oauth2serverstorecfg.RegisterStore(i)
		oauth2serverstorecfg.RegisterJobs(i)
		oauth2servercfg.RegisterServer(i)
	}

	// The store only. settings/privacy's collector and eraser are the service's
	// to register, for the reason every registry in this file is: they need a
	// mapping from a person to the tenants they belong to, and no environment
	// variable can express one.
	if cfg.Settings != nil {
		do.ProvideValue(i, cfg.Settings)
		settingscfg.RegisterStore(i)
	}

	if cfg.Tokens != nil {
		do.ProvideValue(i, cfg.Tokens)
		tokenscfg.RegisterTokenIssuer(i)

		// The primitive registers the minting and the checking halves under one
		// key, tokens.IssuerVerifier. Sign-in only mints and asks for that half,
		// so it is registered here under the narrower name.
		do.Provide(i, func(i do.Injector) (tokens.Issuer, error) {
			return do.Invoke[tokens.IssuerVerifier](i)
		})
	}

	// The service, which is built with the refresh token and recovery code
	// stores always and the magic link store when its block is present. Its
	// token issuer comes from the Tokens block and its directory from
	// the Identity block, so it needs both of them beside it. The authenticator
	// is the application's and is resolved under the same key passwordreset
	// resolves it, so a reset writes a password sign-in can check.
	// Registration, unless the block disables it, also needs the
	// *identity.Service that identitycfg.RegisterService provides. It is not registered here, because
	// an application that already calls that function would then register it
	// twice. A container missing any of these fails at boot naming it.
	//
	// The duplicate-registration note on PasswordReset applies here as well.
	// Configure the block or keep a hand-registered *signin.Service, not both.
	if cfg.SignIn != nil {
		do.ProvideValue(i, cfg.SignIn)
		signincfg.RegisterService(i)
		signincfg.RegisterJobs(i)
	}

	// The ceremony store from this module's half and the relying party from
	// primitives-go's, which is the oauth2 block's pairing made a second time
	// and for the same reason: both halves provide webauthn.SessionStore under
	// one key, and webauthncfg.RegisterRelyingParty resolves that store rather
	// than building a second one nobody else can see. Under the cache provider
	// that is the difference between a working login and a ceremony saved into
	// one store and looked for in another.
	//
	// The embedded half is registered for the same reason it is in the oauth2
	// block — the primitive's registration reads a *webauthncfg.Config, and that
	// struct is embedded in this one — and the relying party is safe to build
	// over a SQL store because webauthncfg.NewRelyingParty validates the relying
	// party's own settings and not the cache block nobody configured.
	if cfg.WebAuthn != nil {
		do.ProvideValue(i, cfg.WebAuthn)
		do.ProvideValue(i, &cfg.WebAuthn.Config)
		webauthnsessionscfg.RegisterSessionStore(i)
		webauthncfg.RegisterRelyingParty(i)
	}

	// The credential store and the ceremony service over the relying party
	// above, so it needs the WebAuthn block beside it. What the service needs
	// beyond that is the application's: the passkeys.UserResolver that says
	// whom a handle names and the passkeys.EnrollmentGate a registration must
	// pass, both required and neither with a default — see passkeyscfg. A
	// container missing any of the three fails at boot naming it.
	if cfg.Passkeys != nil {
		do.ProvideValue(i, cfg.Passkeys)
		passkeyscfg.RegisterStore(i)
		passkeyscfg.RegisterService(i)
	}
}

// registerDurableWorkflows registers the tier that outlives a request: the
// stores, workers, relays, and sweepers.
func registerDurableWorkflows(i do.Injector, cfg *Config) {
	if cfg.Audit != nil {
		do.ProvideValue(i, cfg.Audit)
		auditcfg.RegisterRecorder(i)
		auditcfg.RegisterReader(i)
		// No sweeper: pruning the audit log is a retention.Policy the
		// application appends to its policy set, so that it is scheduled and
		// coordinated by the same jobs.Scheduler as every other one. See
		// auditcfg.NewRetentionPolicy.
		//
		// No collector either: audit/privacy's takes a mapping from a person to
		// the tenants they belong to, and privacyadapters.Register is where a
		// service that has one registers it.
	}

	// Operations is registered before DataPrivacy because DataPrivacy is built
	// on it: the fulfiller registers its kinds into the operations registry and
	// the service starts operations through the operations service. The ordering
	// here is documentation rather than mechanism — do resolves lazily — but the
	// two belong next to each other for the same reason they are validated
	// together in Config.
	//
	// Every bridge, on the same reading of presence the rest of this walk
	// makes: the config names one operations tier, not independently
	// switchable pieces of one, so a deployment that set OPERATIONS_WATCHER_POLL
	// gets a watcher rather than a knob nothing reads. The alternative was a
	// switch here saying which of the loops to start, and there is nothing for
	// one to decide that the config does not already say — the same argument
	// this package's documentation makes about feature flags.
	//
	// What it costs a process that streams nothing is a ticker: do.Provide is
	// lazy, Service.New starts what it resolves, and a watcher nobody has
	// subscribed to reads no rows on a tick. That is what makes "inert for a
	// process that serves no streaming endpoint" true of the loop and not only
	// of the settings.
	//
	// What it costs a process that already built its own watcher is a second
	// ticker, and what the registered one is built without is a wake channel.
	// Both are consequences of the registration rather than of this walk, and
	// operationscfg.RegisterWatcher is where they are argued.
	if cfg.Operations != nil {
		do.ProvideValue(i, cfg.Operations)
		operationscfg.RegisterStore(i)
		operationscfg.RegisterQueue(i)
		operationscfg.RegisterService(i)
		operationscfg.RegisterWorker(i)
		operationscfg.RegisterWatcher(i)
		operationscfg.RegisterJobs(i)
	}

	if cfg.DataPrivacy != nil {
		do.ProvideValue(i, cfg.DataPrivacy)
		dataprivacycfg.RegisterStore(i)
		dataprivacycfg.RegisterArtifactStorage(i)
		dataprivacycfg.RegisterFulfiller(i)
		dataprivacycfg.RegisterService(i)
		dataprivacycfg.RegisterSweeper(i)
	}

	if cfg.JobsPool != nil {
		do.ProvideValue(i, cfg.JobsPool)
		jobscfg.RegisterPool(i)
	}

	if cfg.JobsScheduler != nil {
		do.ProvideValue(i, cfg.JobsScheduler)
		jobscfg.RegisterScheduler(i)
	}

	if cfg.Metering != nil {
		do.ProvideValue(i, cfg.Metering)
		meteringcfg.RegisterStore(i)
		meteringcfg.RegisterRecorder(i)
		meteringcfg.RegisterEnforcer(i)
		meteringcfg.RegisterFlusher(i)
	}

	if cfg.Outbox != nil {
		do.ProvideValue(i, cfg.Outbox)
		outboxcfg.RegisterWriter(i)
		outboxcfg.RegisterRelay(i)
	}

	// The sweeper is no Runner and gets no place in Service's shutdown order,
	// because it is not a loop: it is a retention.Policy set swept by a
	// jobs.Job the application schedules, the same shape the audit log's own
	// pruning takes. What this walk registers is the sweeper; which policies it
	// enforces is the []retention.Policy the application registers, since what
	// a deployment is allowed to keep and for how long is not a platform
	// decision.
	if cfg.Retention != nil {
		do.ProvideValue(i, cfg.Retention)
		retentioncfg.RegisterSweeper(i)
	}

	if cfg.Saga != nil {
		do.ProvideValue(i, cfg.Saga)
		sagacfg.RegisterStore(i)
		sagacfg.RegisterWorker(i)
		sagacfg.RegisterJobs(i)

		// The outbox publisher is the seam between the two packages, so it is
		// registered only when both ends were configured. Without an outbox,
		// the application names its own saga.EventPublisher — or names none,
		// since sagacfg.RegisterWorker resolves the publisher optionally and a
		// worker without one still advances instances.
		if cfg.Outbox != nil {
			sagacfg.RegisterOutboxEventPublisher(i)
		}
	}

	// A waitlist outlives the request that joined it — somebody signs up in
	// March and is invited in June — which is what puts it in this tier rather
	// than beside the settings store above.
	if cfg.Waitlists != nil {
		do.ProvideValue(i, cfg.Waitlists)
		waitlistscfg.RegisterStore(i)
	}

	if cfg.Webhooks != nil {
		do.ProvideValue(i, cfg.Webhooks)
		webhookscfg.RegisterStore(i)
		webhookscfg.RegisterDispatcher(i)
		webhookscfg.RegisterWorker(i)

		// The emitter is the seam between the two packages, as the saga's
		// outbox publisher is above, so it is registered only when both ends
		// were configured. It needs the webhooks.Catalog the dispatcher already
		// resolves, and nothing else the application owes.
		if cfg.Outbox != nil {
			webhookscfg.RegisterEmitter(i)
		}
	}

	// Recording is on wherever it can be: a service that keeps an audit log and
	// publishes events records an entry and an event beside every write a
	// platform store makes, through each config package's RecordingHooks,
	// without registering a hook. A package the application wants silent is one
	// whose NoopHooks it registers by name; see recordingcfg.InvokeHooks for the
	// order every package resolves its hooks in.
	//
	// The Recorder resolves a callers.PrincipalExtractor, which is the
	// application's. A service that configured all three blocks and registered
	// no extractor fails at boot naming it, rather than recording every write as
	// unattributed.
	//
	// A service that configured Audit without the other two records nothing,
	// and New says so when it starts. The Recording block only says where
	// entries are filed, and Config refuses one set without the three it would
	// file them through.
	if cfg.Recording != nil {
		do.ProvideValue(i, cfg.Recording)
	}

	if cfg.records() {
		recordingcfg.Register(i)
	}
}

// registerServers registers ingress: the encoder/decoder, the router built on
// it, the two servers, and the gRPC-web route that carries the second over the
// first.
func registerServers(i do.Injector, cfg *Config) {
	// The encoder/decoder resolves its config by value, not by pointer.
	if cfg.Encoding != nil {
		do.ProvideValue(i, *cfg.Encoding)
		encoding.RegisterServerEncoderDecoder(i)
	}

	if cfg.Routing != nil {
		do.ProvideValue(i, cfg.Routing)
		routingcfg.RegisterRouter(i)
	}

	// The HTTP server resolves its config by value, not by pointer, and takes
	// the service name as an argument because string is too generic a type to
	// resolve from an injector unambiguously.
	if cfg.HTTPServer != nil {
		do.ProvideValue(i, *cfg.HTTPServer)
		httpserver.RegisterHTTPServer(i, cfg.Name)
	}

	if cfg.GRPCServer != nil {
		do.ProvideValue(i, cfg.GRPCServer)
		grpcserver.RegisterGRPCServer(i)
	}

	// gRPC-web joins the two, so it is registered beside them rather than
	// inside either: it is built over the gRPC server and mounted on the
	// HTTP server's router.
	if cfg.GRPCWeb != nil {
		do.ProvideValue(i, cfg.GRPCWeb)
		registerGRPCWeb(i, cfg)
	}
}
