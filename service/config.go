package service

import (
	"context"
	"time"

	auditcfg "github.com/primandproper/platform-go/v15/audit/config"
	oauth2clientscfg "github.com/primandproper/platform-go/v15/authentication/oauth2clients/config"
	oauth2serverstorecfg "github.com/primandproper/platform-go/v15/authentication/oauth2serverstore/config"
	passkeyscfg "github.com/primandproper/platform-go/v15/authentication/passkeys/config"
	passwordresetcfg "github.com/primandproper/platform-go/v15/authentication/passwordreset/config"
	signincfg "github.com/primandproper/platform-go/v15/authentication/signin/config"
	webauthnsessionscfg "github.com/primandproper/platform-go/v15/authentication/webauthnsessions/config"
	billingcfg "github.com/primandproper/platform-go/v15/billing/config"
	commentscfg "github.com/primandproper/platform-go/v15/comments/config"
	dataprivacycfg "github.com/primandproper/platform-go/v15/dataprivacy/config"
	entitlementscfg "github.com/primandproper/platform-go/v15/entitlements/config"
	identitycfg "github.com/primandproper/platform-go/v15/identity/config"
	"github.com/primandproper/platform-go/v15/internal/subdefaults"
	issuereportscfg "github.com/primandproper/platform-go/v15/issuereports/config"
	linkscfg "github.com/primandproper/platform-go/v15/links/config"
	mediaregistrycfg "github.com/primandproper/platform-go/v15/mediaregistry/config"
	meteringcfg "github.com/primandproper/platform-go/v15/metering/config"
	notificationscfg "github.com/primandproper/platform-go/v15/notifications/config"
	operationscfg "github.com/primandproper/platform-go/v15/operations/config"
	outboxcfg "github.com/primandproper/platform-go/v15/outbox/config"
	rbaccfg "github.com/primandproper/platform-go/v15/rbac/config"
	recordingcfg "github.com/primandproper/platform-go/v15/recording/config"
	retentioncfg "github.com/primandproper/platform-go/v15/retention/config"
	sagacfg "github.com/primandproper/platform-go/v15/saga/config"
	settingscfg "github.com/primandproper/platform-go/v15/settings/config"
	shreddingcfg "github.com/primandproper/platform-go/v15/shredding/config"
	waitlistscfg "github.com/primandproper/platform-go/v15/waitlists/config"
	webhookscfg "github.com/primandproper/platform-go/v15/webhooks/config"

	analyticscfg "github.com/primandproper/primitives-go/v3/analytics/config"
	tokenscfg "github.com/primandproper/primitives-go/v3/authentication/tokens/config"
	capitalismcfg "github.com/primandproper/primitives-go/v3/capitalism/config"
	circuitbreakingcfg "github.com/primandproper/primitives-go/v3/circuitbreaking/config"
	partitionedcfg "github.com/primandproper/primitives-go/v3/circuitbreaking/partitioned/config"
	primitivesconfig "github.com/primandproper/primitives-go/v3/config"
	"github.com/primandproper/primitives-go/v3/config/cfgnorm"
	"github.com/primandproper/primitives-go/v3/cookies"
	encryptioncfg "github.com/primandproper/primitives-go/v3/cryptography/encryption/config"
	databasecfg "github.com/primandproper/primitives-go/v3/database/config"
	distributedlockcfg "github.com/primandproper/primitives-go/v3/distributedlock/config"
	emailcfg "github.com/primandproper/primitives-go/v3/email/config"
	embeddingscfg "github.com/primandproper/primitives-go/v3/embeddings/config"
	"github.com/primandproper/primitives-go/v3/encoding"
	platformerrors "github.com/primandproper/primitives-go/v3/errors"
	eventstreamcfg "github.com/primandproper/primitives-go/v3/eventstream/config"
	featureflagscfg "github.com/primandproper/primitives-go/v3/featureflags/config"
	"github.com/primandproper/primitives-go/v3/httpclient"
	jobscfg "github.com/primandproper/primitives-go/v3/jobs/config"
	llmcfg "github.com/primandproper/primitives-go/v3/llm/config"
	messagequeuecfg "github.com/primandproper/primitives-go/v3/messagequeue/config"
	asyncnotifcfg "github.com/primandproper/primitives-go/v3/notifications/async/config"
	mobilenotifcfg "github.com/primandproper/primitives-go/v3/notifications/mobile/config"
	"github.com/primandproper/primitives-go/v3/observability"
	ratelimitingcfg "github.com/primandproper/primitives-go/v3/ratelimiting/config"
	retrycfg "github.com/primandproper/primitives-go/v3/retry/config"
	routingcfg "github.com/primandproper/primitives-go/v3/routing/config"
	secretscfg "github.com/primandproper/primitives-go/v3/secrets/config"
	grpcserver "github.com/primandproper/primitives-go/v3/server/grpc"
	httpserver "github.com/primandproper/primitives-go/v3/server/http"
	uploadscfg "github.com/primandproper/primitives-go/v3/uploads/config"
	inboundcfg "github.com/primandproper/primitives-go/v3/webhooks/inbound/config"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

// Config describes a whole service: its name, its observability, and one
// pointer sub-config per subsystem it is made of.
//
// Every sub-config carries `env:",init"`, which is what lets a deployment
// configure a subsystem from environment variables alone — without it, env
// parsing skips a nil pointer and DATABASE_WRITE_CONNECTION_HOST is silently
// never read. The tag allocates every pointer whether or not anyone wanted the
// subsystem, so ValidateWithContext normalizes first and releases the ones
// nothing was put into. After that, non-nil means the operator configured it.
//
// The generic subsystems are the only deliberate absences, and the list is
// exhaustive: cache.Cache[T], idempotency.Manager[T], sessions, timers,
// workqueue, and the two search indexes are registered per concrete type, with
// an index name or a type argument no config can supply, so they stay explicit
// calls to their own Register functions on the injector this package does not
// hide. The same goes for the config-less primitives — clock.RegisterClock,
// qrcodes.RegisterBuilder, random.RegisterGenerator — which have no presence to
// read.
//
// Exhaustive is the property, and it is one this paragraph asserted for a while
// without holding. Six config packages shipped a Register bridge with no field
// here to switch it on — links, mediaregistry, entitlements, the two halves of
// the authentication split, and primitives-go's inbound webhooks — so the only
// way to configure any of them was to reach past this struct and assemble the
// sub-config by hand, which is the composition root not being one. Nothing
// reported it: a bridge nobody calls still compiles, and a field nobody wrote is
// not a field anything can notice. TestEveryConfigPackageHasAField is what
// notices now, by reading the tree rather than this sentence. Its roster names
// the packages deliberately without a field, each with the reason: the generic
// three, and any package a deployment composes itself rather than switching on
// here, which a new package may be — there is no pressure to fit one to this
// struct just to pass the test.
//
// The health registry is the one config-less thing this package does register,
// because it is not a primitive: it is a reading of everything else that got
// registered, which is a question only the composition root can answer.
type Config struct {
	_ struct{} `json:"-" yaml:"-"`

	Analytics            *analyticscfg.Config         `env:",init" envPrefix:"ANALYTICS_"              json:"analytics,omitempty"            yaml:"analytics,omitempty"`
	AsyncNotifications   *asyncnotifcfg.Config        `env:",init" envPrefix:"ASYNC_NOTIFICATIONS_"    json:"asyncNotifications,omitempty"   yaml:"asyncNotifications,omitempty"`
	Audit                *auditcfg.Config             `env:",init" envPrefix:"AUDIT_"                  json:"audit,omitempty"                yaml:"audit,omitempty"`
	Authorization        *rbaccfg.Config              `env:",init" envPrefix:"AUTHORIZATION_"          json:"authorization,omitempty"        yaml:"authorization,omitempty"`
	Billing              *billingcfg.Config           `env:",init" envPrefix:"BILLING_"                json:"billing,omitempty"              yaml:"billing,omitempty"`
	Capitalism           *capitalismcfg.Config        `env:",init" envPrefix:"CAPITALISM_"             json:"capitalism,omitempty"           yaml:"capitalism,omitempty"`
	CircuitBreaking      *circuitbreakingcfg.Config   `env:",init" envPrefix:"CIRCUIT_BREAKING_"       json:"circuitBreaking,omitempty"      yaml:"circuitBreaking,omitempty"`
	Comments             *commentscfg.Config          `env:",init" envPrefix:"COMMENTS_"               json:"comments,omitempty"             yaml:"comments,omitempty"`
	Cookies              *cookies.Config              `env:",init" envPrefix:"COOKIES_"                json:"cookies,omitempty"              yaml:"cookies,omitempty"`
	DataPrivacy          *dataprivacycfg.Config       `env:",init" envPrefix:"DATA_PRIVACY_"           json:"dataPrivacy,omitempty"          yaml:"dataPrivacy,omitempty"`
	Database             *databasecfg.Config          `env:",init" envPrefix:"DATABASE_"               json:"database,omitempty"             yaml:"database,omitempty"`
	DistributedLock      *distributedlockcfg.Config   `env:",init" envPrefix:"DISTRIBUTED_LOCK_"       json:"distributedLock,omitempty"      yaml:"distributedLock,omitempty"`
	Email                *emailcfg.Config             `env:",init" envPrefix:"EMAIL_"                  json:"email,omitempty"                yaml:"email,omitempty"`
	Embeddings           *embeddingscfg.Config        `env:",init" envPrefix:"EMBEDDINGS_"             json:"embeddings,omitempty"           yaml:"embeddings,omitempty"`
	Encoding             *encoding.Config             `env:",init" envPrefix:"ENCODING_"               json:"encoding,omitempty"             yaml:"encoding,omitempty"`
	Encryption           *encryptioncfg.Config        `env:",init" envPrefix:"ENCRYPTION_"             json:"encryption,omitempty"           yaml:"encryption,omitempty"`
	Entitlements         *entitlementscfg.Config      `env:",init" envPrefix:"ENTITLEMENTS_"           json:"entitlements,omitempty"         yaml:"entitlements,omitempty"`
	Shredding            *shreddingcfg.Config         `env:",init" envPrefix:"SHREDDING_"              json:"shredding,omitempty"            yaml:"shredding,omitempty"`
	EventStream          *eventstreamcfg.Config       `env:",init" envPrefix:"EVENT_STREAM_"           json:"eventStream,omitempty"          yaml:"eventStream,omitempty"`
	FeatureFlags         *featureflagscfg.Config      `env:",init" envPrefix:"FEATURE_FLAGS_"          json:"featureFlags,omitempty"         yaml:"featureFlags,omitempty"`
	GRPCServer           *grpcserver.Config           `env:",init" envPrefix:"GRPC_SERVER_"            json:"grpcServer,omitempty"           yaml:"grpcServer,omitempty"`
	GRPCWeb              *GRPCWebConfig               `env:",init" envPrefix:"GRPC_WEB_"               json:"grpcWeb,omitempty"              yaml:"grpcWeb,omitempty"`
	HTTPClient           *httpclient.Config           `env:",init" envPrefix:"HTTP_CLIENT_"            json:"httpClient,omitempty"           yaml:"httpClient,omitempty"`
	HTTPServer           *httpserver.Config           `env:",init" envPrefix:"HTTP_SERVER_"            json:"httpServer,omitempty"           yaml:"httpServer,omitempty"`
	Identity             *identitycfg.Config          `env:",init" envPrefix:"IDENTITY_"               json:"identity,omitempty"             yaml:"identity,omitempty"`
	InboundWebhooks      *inboundcfg.Config           `env:",init" envPrefix:"INBOUND_WEBHOOKS_"       json:"inboundWebhooks,omitempty"      yaml:"inboundWebhooks,omitempty"`
	IssueReports         *issuereportscfg.Config      `env:",init" envPrefix:"ISSUE_REPORTS_"          json:"issueReports,omitempty"         yaml:"issueReports,omitempty"`
	JobsPool             *jobscfg.PoolConfig          `env:",init" envPrefix:"JOBS_POOL_"              json:"jobsPool,omitempty"             yaml:"jobsPool,omitempty"`
	JobsScheduler        *jobscfg.SchedulerConfig     `env:",init" envPrefix:"JOBS_SCHEDULER_"         json:"jobsScheduler,omitempty"        yaml:"jobsScheduler,omitempty"`
	KeyedCircuitBreaking *partitionedcfg.Config       `env:",init" envPrefix:"KEYED_CIRCUIT_BREAKING_" json:"keyedCircuitBreaking,omitempty" yaml:"keyedCircuitBreaking,omitempty"`
	Links                *linkscfg.Config             `env:",init" envPrefix:"LINKS_"                  json:"links,omitempty"                yaml:"links,omitempty"`
	LLM                  *llmcfg.Config               `env:",init" envPrefix:"LLM_"                    json:"llm,omitempty"                  yaml:"llm,omitempty"`
	MediaRegistry        *mediaregistrycfg.Config     `env:",init" envPrefix:"MEDIA_REGISTRY_"         json:"mediaRegistry,omitempty"        yaml:"mediaRegistry,omitempty"`
	MessageQueue         *messagequeuecfg.Config      `env:",init" envPrefix:"MESSAGE_QUEUE_"          json:"messageQueue,omitempty"         yaml:"messageQueue,omitempty"`
	Metering             *meteringcfg.Config          `env:",init" envPrefix:"METERING_"               json:"metering,omitempty"             yaml:"metering,omitempty"`
	MobileNotifications  *mobilenotifcfg.Config       `env:",init" envPrefix:"MOBILE_NOTIFICATIONS_"   json:"mobileNotifications,omitempty"  yaml:"mobileNotifications,omitempty"`
	Notifications        *notificationscfg.Config     `env:",init" envPrefix:"NOTIFICATIONS_"          json:"notifications,omitempty"        yaml:"notifications,omitempty"`
	OAuth2Clients        *oauth2clientscfg.Config     `env:",init" envPrefix:"OAUTH2_CLIENTS_"         json:"oauth2Clients,omitempty"        yaml:"oauth2Clients,omitempty"`
	OAuth2Server         *oauth2serverstorecfg.Config `env:",init" envPrefix:"OAUTH2_SERVER_"          json:"oauth2Server,omitempty"         yaml:"oauth2Server,omitempty"`
	Operations           *operationscfg.Config        `env:",init" envPrefix:"OPERATIONS_"             json:"operations,omitempty"           yaml:"operations,omitempty"`
	Outbox               *outboxcfg.Config            `env:",init" envPrefix:"OUTBOX_"                 json:"outbox,omitempty"               yaml:"outbox,omitempty"`
	Passkeys             *passkeyscfg.Config          `env:",init" envPrefix:"PASSKEYS_"               json:"passkeys,omitempty"             yaml:"passkeys,omitempty"`
	PasswordReset        *passwordresetcfg.Config     `env:",init" envPrefix:"PASSWORD_RESET_"         json:"passwordReset,omitempty"        yaml:"passwordReset,omitempty"`
	RateLimiting         *ratelimitingcfg.Config      `env:",init" envPrefix:"RATE_LIMITING_"          json:"rateLimiting,omitempty"         yaml:"rateLimiting,omitempty"`
	Recording            *recordingcfg.Config         `env:",init" envPrefix:"RECORDING_"              json:"recording,omitempty"            yaml:"recording,omitempty"`
	Retention            *retentioncfg.Config         `env:",init" envPrefix:"RETENTION_"              json:"retention,omitempty"            yaml:"retention,omitempty"`
	Retry                *retrycfg.Config             `env:",init" envPrefix:"RETRY_"                  json:"retry,omitempty"                yaml:"retry,omitempty"`
	Routing              *routingcfg.Config           `env:",init" envPrefix:"ROUTING_"                json:"routing,omitempty"              yaml:"routing,omitempty"`
	Saga                 *sagacfg.Config              `env:",init" envPrefix:"SAGA_"                   json:"saga,omitempty"                 yaml:"saga,omitempty"`
	Secrets              *secretscfg.Config           `env:",init" envPrefix:"SECRETS_"                json:"secrets,omitempty"              yaml:"secrets,omitempty"`
	Settings             *settingscfg.Config          `env:",init" envPrefix:"SETTINGS_"               json:"settings,omitempty"             yaml:"settings,omitempty"`
	SignIn               *signincfg.Config            `env:",init" envPrefix:"SIGN_IN_"                json:"signIn,omitempty"               yaml:"signIn,omitempty"`
	Tokens               *tokenscfg.Config            `env:",init" envPrefix:"TOKENS_"                 json:"tokens,omitempty"               yaml:"tokens,omitempty"`
	Uploads              *uploadscfg.Config           `env:",init" envPrefix:"UPLOADS_"                json:"uploads,omitempty"              yaml:"uploads,omitempty"`
	Waitlists            *waitlistscfg.Config         `env:",init" envPrefix:"WAITLISTS_"              json:"waitlists,omitempty"            yaml:"waitlists,omitempty"`
	WebAuthn             *webauthnsessionscfg.Config  `env:",init" envPrefix:"WEBAUTHN_"               json:"webAuthn,omitempty"             yaml:"webAuthn,omitempty"`
	Webhooks             *webhookscfg.Config          `env:",init" envPrefix:"WEBHOOKS_"               json:"webhooks,omitempty"             yaml:"webhooks,omitempty"`

	// Name identifies the service. It is the name the HTTP server reports and
	// the default ServiceName for each observability pillar.
	Name string `env:"NAME" json:"name,omitempty" yaml:"name,omitempty"`

	// Observability is a value rather than a pointer: every service has the
	// four pillars, and a pillar naming no provider is already its own noop, so
	// there is nothing for absence to mean here that an unconfigured pillar
	// does not already mean.
	Observability observability.Config `envPrefix:"OBSERVABILITY_" json:"observability,omitzero" yaml:"observability,omitempty"`

	// ShutdownTimeout bounds the whole of Service.Shutdown: draining ingress,
	// closing every background loop, the final flushes, and releasing the
	// clients.
	//
	// One budget rather than one per phase, because what an orchestrator gives
	// a process is a single number — Kubernetes' terminationGracePeriodSeconds
	// — and per-phase timeouts that sum to more than it are timeouts nobody
	// honors. The phases therefore compete for it, which is a second reason the
	// shutdown order is what it is.
	ShutdownTimeout primitivesconfig.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"30s" json:"shutdownTimeout,omitzero" yaml:"shutdownTimeout,omitempty"`
}

// DefaultShutdownTimeout is the budget Service.Shutdown gets when the config
// names none. It is the same thirty seconds Kubernetes defaults
// terminationGracePeriodSeconds to, so a service that configures neither is
// bounded by its own deadline rather than by a SIGKILL.
const DefaultShutdownTimeout = 30 * time.Second

var _ validation.ValidatableWithContext = (*Config)(nil)

// EnsureDefaults propagates Name to the observability pillars that have no
// ServiceName of their own, so a service names itself once instead of four
// more times. A pillar that was given its own name keeps it, and so does a
// shutdown budget that was set.
func (cfg *Config) EnsureDefaults() {
	// Applied here as well as through envDefault, because a Config assembled in
	// code never goes through env parsing, and an unset budget would otherwise
	// make every shutdown an expired deadline.
	if cfg.ShutdownTimeout == 0 {
		cfg.ShutdownTimeout = primitivesconfig.Duration(DefaultShutdownTimeout)
	}

	if cfg.Name == "" {
		return
	}

	for _, name := range []*string{
		&cfg.Observability.Logging.ServiceName,
		&cfg.Observability.Metrics.ServiceName,
		&cfg.Observability.Tracing.ServiceName,
		&cfg.Observability.Profiling.ServiceName,
	} {
		if *name == "" {
			*name = cfg.Name
		}
	}
}

// ValidateWithContext applies defaults, normalizes, defaults again, and then
// validates whatever survives.
//
// The order is the whole method. This config's own defaults first, so a service
// that named itself once is not failed for the four pillar names it did not
// repeat. Normalization second, and it is the load-bearing step: until the
// sub-configs `env:",init"` allocated and nobody filled in have been released,
// every subsystem looks configured and the validation below is a validation of
// the entire module.
//
// The surviving sub-configs' own defaults third, and only third. Every
// constructor in this module applies a config's defaults before validating it,
// because an unset field with a documented default is not a validation failure;
// a parent that validates a sub-config it did not construct has to do the same
// or it enforces rules the constructor never would. It cannot happen any
// earlier — defaulting before normalization fills in every allocated
// sub-config, and nothing would ever look unconfigured again.
//
// The sub-config rules are then deliberately empty. ozzo dereferences a field
// pointer once and validates whatever implements ValidatableWithContext, which
// for a *T field is the sub-config itself and for a nil one is nothing — so
// listing a field is exactly the rule "if this subsystem is present, it
// validates itself". Nothing here second-guesses what a sub-config considers
// valid; a nil one is not a subsystem with missing settings, it is a subsystem
// this service is not made of.
//
// Observability is listed through a closure rather than plainly because it is a
// value field, and ozzo's dereference lands on the value, whose method set does
// not include a pointer-receiver ValidateWithContext.
func (cfg *Config) ValidateWithContext(ctx context.Context) error {
	cfg.EnsureDefaults()

	if err := cfgnorm.UnconfiguredToNil(cfg); err != nil {
		return err
	}

	if err := subdefaults.Ensure(cfg); err != nil {
		return err
	}

	// The third cross-subsystem rule, and the same silence the two below
	// refuse: a gRPC-web prefix with no gRPC server behind it, or no HTTP server
	// to mount it on, is a route every browser call 404s on, and one with no
	// cookie keys hands every browser's refresh token to page JavaScript. It is checked
	// ahead of the struct rather than inside it so the sentinel survives —
	// ozzo's errors do not unwrap — because the mount refuses an unvalidated
	// Config with the same one.
	if err := grpcWebRequirement(cfg); err != nil {
		return err
	}

	return validation.ValidateStructWithContext(ctx, cfg,
		validation.Field(&cfg.Name, validation.Required),
		// A negative budget is an operator error worth reporting rather than
		// quietly correcting; a zero one has already been defaulted above.
		validation.Field(&cfg.ShutdownTimeout, validation.Min(time.Duration(0))),
		validation.Field(&cfg.Observability, validation.By(func(any) error {
			return cfg.Observability.ValidateWithContext(ctx)
		})),
		validation.Field(&cfg.Analytics),
		validation.Field(&cfg.AsyncNotifications),
		validation.Field(&cfg.Audit),
		validation.Field(&cfg.Authorization),
		validation.Field(&cfg.Billing),
		validation.Field(&cfg.Capitalism),
		validation.Field(&cfg.CircuitBreaking),
		validation.Field(&cfg.Comments),
		validation.Field(&cfg.Cookies),
		// The first cross-subsystem rule in this list, and it earns the exception
		// because the alternative is silence. dataprivacy runs its exports and
		// erasures as operations, so a service configured for privacy requests
		// and not for operations resolves a Service that accepts a subject's
		// request, records it, and has nothing anywhere that will ever fulfill
		// it — discovered thirty days later by the subject rather than at boot.
		validation.Field(&cfg.DataPrivacy, validation.By(func(any) error {
			if cfg.DataPrivacy != nil && cfg.Operations == nil {
				return platformerrors.New(
					"dataprivacy is configured but operations is not; dataprivacy requests are fulfilled " +
						"as operations, so both are needed")
			}

			return nil
		})),
		validation.Field(&cfg.Database),
		validation.Field(&cfg.DistributedLock),
		validation.Field(&cfg.Email),
		validation.Field(&cfg.Embeddings),
		validation.Field(&cfg.Encoding),
		validation.Field(&cfg.Encryption),
		validation.Field(&cfg.Entitlements),
		validation.Field(&cfg.EventStream),
		validation.Field(&cfg.FeatureFlags),
		validation.Field(&cfg.GRPCServer),
		validation.Field(&cfg.GRPCWeb),
		validation.Field(&cfg.HTTPClient),
		validation.Field(&cfg.HTTPServer),
		validation.Field(&cfg.Identity),
		validation.Field(&cfg.InboundWebhooks),
		validation.Field(&cfg.IssueReports),
		validation.Field(&cfg.JobsPool),
		validation.Field(&cfg.JobsScheduler),
		validation.Field(&cfg.KeyedCircuitBreaking),
		validation.Field(&cfg.Links),
		validation.Field(&cfg.LLM),
		validation.Field(&cfg.MediaRegistry),
		validation.Field(&cfg.MessageQueue),
		validation.Field(&cfg.Metering),
		validation.Field(&cfg.MobileNotifications),
		validation.Field(&cfg.Notifications),
		validation.Field(&cfg.OAuth2Clients),
		validation.Field(&cfg.OAuth2Server),
		validation.Field(&cfg.Operations),
		validation.Field(&cfg.Outbox),
		validation.Field(&cfg.Passkeys),
		validation.Field(&cfg.PasswordReset),
		validation.Field(&cfg.RateLimiting),
		// The second cross-subsystem rule, for the reason the first one has: the
		// block only says where entries are filed, and recording is on when the
		// three things it writes through are. A deployment that set
		// RECORDING_FILE_BY without them asked for a filing rule over a log
		// nothing writes to.
		validation.Field(&cfg.Recording, validation.By(func(any) error {
			if cfg.Recording != nil && !cfg.records() {
				return platformerrors.New(
					"recording is configured but audit, webhooks and outbox are not all configured; " +
						"a store write's entries and event are written through all three")
			}

			return nil
		})),
		validation.Field(&cfg.Retention),
		validation.Field(&cfg.Retry),
		validation.Field(&cfg.Routing),
		validation.Field(&cfg.Saga),
		validation.Field(&cfg.Secrets),
		validation.Field(&cfg.Settings),
		validation.Field(&cfg.Shredding),
		validation.Field(&cfg.SignIn),
		validation.Field(&cfg.Tokens),
		validation.Field(&cfg.Uploads),
		validation.Field(&cfg.Waitlists),
		validation.Field(&cfg.WebAuthn),
		validation.Field(&cfg.Webhooks),
	)
}

// records reports whether a service built from cfg records an audit entry and
// an event beside every platform write: whether the three things a
// recording.Recorder writes through are all configured.
func (cfg *Config) records() bool {
	return cfg.Audit != nil && cfg.Webhooks != nil && cfg.Outbox != nil
}
