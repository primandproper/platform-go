// Package sessionscfg assembles a session store, and optionally a cookie-bound
// manager, from environment configuration. Sessions live either in a cache — the
// default — or in a SQL table.
//
// The choice is not a performance one. The database provider is for deployments
// where losing the cache must not sign everybody out, and where a sign-out has
// to be enforceable rather than very nearly enforceable; it is also the only
// provider with rows to sweep, which is what SweepInterval is for.
//
// NewStore builds the store alone and never reads CookieName. Only NewManager
// binds sessions to a cookie, which is why a caller that carries session
// identifiers some other way never configures one.
package sessionscfg

import (
	"context"
	"strings"
	"time"

	"github.com/primandproper/platform-go/v16/internal/scheduledjob"
	"github.com/primandproper/platform-go/v16/sessions"
	sessionscache "github.com/primandproper/platform-go/v16/sessions/cache"
	sessionsdatabase "github.com/primandproper/platform-go/v16/sessions/database"
	sessionshttp "github.com/primandproper/platform-go/v16/sessions/http"

	cachecfg "github.com/primandproper/primitives-go/v3/cache/config"
	"github.com/primandproper/primitives-go/v3/config"
	"github.com/primandproper/primitives-go/v3/config/cfgnorm"
	"github.com/primandproper/primitives-go/v3/cookies"
	"github.com/primandproper/primitives-go/v3/database"
	"github.com/primandproper/primitives-go/v3/errors"
	jobscfg "github.com/primandproper/primitives-go/v3/jobs/config"
	"github.com/primandproper/primitives-go/v3/pointer"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

const (
	// ProviderCache stores sessions in a cache — redis for a fleet, memory for
	// tests. The default answer.
	ProviderCache = "cache"
	// ProviderDatabase stores sessions in a SQL table, for deployments where
	// losing the cache must not sign everybody out and a sign-out has to be
	// enforceable rather than very nearly enforceable.
	ProviderDatabase = "database"
)

// DefaultSweepInterval is how often the database provider removes rows whose
// deadlines have passed, when nothing says otherwise. It is ignored by the
// cache provider, which reclaims its own entries.
const DefaultSweepInterval = 5 * time.Minute

// Config assembles a session store, and optionally a cookie-bound manager, from
// environment configuration.
type Config struct {
	_ struct{} `json:"-" yaml:"-"`

	// SweepInterval is how often the database provider removes rows whose
	// deadlines have passed. It is ignored by the cache provider. Unset takes
	// DefaultSweepInterval; zero starts no sweeper.
	//
	// Starting no sweeper is right when a scheduler calls Sweep instead — one
	// sweep for the fleet rather than one per replica — and wrong when nothing
	// else does, since the table then grows with every session ever created.
	// That asymmetry is why the sweeper is what an unconfigured database Config
	// gets, and why the pointer is here: unset and zero are different answers,
	// and a time.Duration has only one way to say both.
	//
	// In the environment that is an absent SWEEP_INTERVAL against
	// SWEEP_INTERVAL=0.
	SweepInterval *config.Duration `env:"SWEEP_INTERVAL" json:"sweepInterval,omitempty" yaml:"sweepInterval,omitempty"`

	// SweepJob is the scheduled sweep NewJobs renders under the database
	// provider: the backend's Sweep, run once across a fleet under the
	// scheduler's lock rather than once per replica. It runs unless Disabled,
	// every DefaultSweepInterval unless it names its own schedule. It is
	// independent of SweepInterval's in-process loop, which is the sweep a
	// deployment with no scheduler still gets; a fleet that schedules this job
	// can set SWEEP_INTERVAL=0 and leave the one.
	SweepJob jobscfg.JobConfig `env:",init" envPrefix:"SWEEP_JOB_" json:"sweepJob,omitzero" yaml:"sweepJob,omitempty"`

	// IdleTimeout bounds how long a session may go unread. Unset takes
	// sessions.DefaultIdleTimeout; zero disables it, leaving AbsoluteTimeout as
	// the only deadline and, with no idle deadline to refresh, nothing for a
	// read to touch.
	//
	// The pointer is what puts that off-switch in reach. A time.Duration has
	// one zero and two things to say with it, and the two readings do not cost
	// the same: a deployment that said nothing wants the documented half hour,
	// not sessions that survive a year of inactivity. So a nil is the one that
	// said nothing and takes the default, and a spelled zero survives to the
	// store, which already reads a non-positive idle timeout as disabled.
	//
	// In the environment that is an absent IDLE_TIMEOUT against IDLE_TIMEOUT=0.
	IdleTimeout *config.Duration `env:"IDLE_TIMEOUT" json:"idleTimeout,omitempty" yaml:"idleTimeout,omitempty"`

	// TouchInterval is how much of the idle window must elapse before a read
	// refreshes the idle deadline. Unset leaves the store to pick one; zero
	// refreshes on every read, which at any real request rate is a write per
	// request. See sessions.Policy for what the interval buys and what it
	// costs.
	//
	// It is the one field here EnsureDefaults leaves alone, and the pointer
	// records that as well as it records the zero. The store's own default is
	// clamped to fit inside whatever idle window it ends up with, so a Config
	// that spelled sessions.DefaultTouchInterval out would turn a short
	// IdleTimeout into sessions.ErrTouchExceedsIdleTimeout — an error nobody
	// asked for, since an explicit interval that does not fit is rejected and a
	// default one is not. Unset therefore means whatever the store works out,
	// and only an interval the deployment spelled is passed through.
	//
	// In the environment that is an absent TOUCH_INTERVAL against
	// TOUCH_INTERVAL=0.
	TouchInterval *config.Duration `env:"TOUCH_INTERVAL" json:"touchInterval,omitempty" yaml:"touchInterval,omitempty"`

	// Provider selects where sessions live: cache or database.
	Provider string `env:"PROVIDER" json:"provider,omitempty" yaml:"provider,omitempty"`

	// Database configures the store when Provider is database. The dialect
	// comes from the database.Client rather than from here.
	Database sessionsdatabase.Config `env:",init" envPrefix:"DATABASE_" json:"database,omitzero" yaml:"database,omitempty"`

	// CookieName is the cookie a session identifier travels in. It is read only
	// by NewManager; a caller building a bare store never sees a cookie.
	CookieName string `env:"COOKIE_NAME" json:"cookieName,omitempty" yaml:"cookieName,omitempty"`

	// Cache configures the store when Provider is cache. Use the redis
	// provider in production: the memory provider is per-process, so two
	// replicas do not share sessions and a user is signed in to whichever one
	// their request lands on.
	Cache cachecfg.Config `env:",init" envPrefix:"CACHE_" json:"cache,omitzero" yaml:"cache,omitempty"`

	// AbsoluteTimeout bounds a session's total lifetime from the moment it was
	// established. Nothing extends it — not activity, not renewal — which is
	// what makes it the only bound on a cookie somebody stole. Unset takes
	// sessions.DefaultAbsoluteTimeout.
	//
	// It is deliberately the one timeout here that is not a pointer. A store
	// with neither timeout enforces nothing and is refused — see
	// sessions.ErrNoTimeout — so at most one of the two may be switched off,
	// and this is the one that still bounds a session nobody stops using. A
	// deployment that wants it gone anyway says so to the store, through
	// WithStoreOptions, where nothing can mistake it for an unset environment
	// variable.
	AbsoluteTimeout config.Duration `env:"ABSOLUTE_TIMEOUT" json:"absoluteTimeout,omitempty" yaml:"absoluteTimeout,omitempty"`
}

var _ validation.ValidatableWithContext = (*Config)(nil)

// EnsureDefaults fills in unset fields.
//
// The timeouts are defaulted here rather than left to the store so that a
// Config reads as what it will actually do. Three fields need a pointer before
// that is even possible, because each has a spelled zero that means something
// other than "unset": only a nil is unset, so a zero reaching this method is a
// deployment asking for no sweeper, no idle timeout or a refresh on every read,
// and is left alone.
//
// Two of the three are then deliberately left undefaulted anyway. SweepInterval
// is not defaulted for the cache provider, which has nothing to sweep, and
// TouchInterval is not defaulted at all: the store picks one against the idle
// window it ends up with, and a Config that picked first would reject short idle
// timeouts the store accepts. See those fields for the long form.
func (cfg *Config) EnsureDefaults() {
	if cfg.Provider == "" {
		cfg.Provider = ProviderCache
	}
	if cfg.AbsoluteTimeout == 0 {
		cfg.AbsoluteTimeout = config.Duration(sessions.DefaultAbsoluteTimeout)
	}
	if cfg.IdleTimeout == nil {
		cfg.IdleTimeout = pointer.To(config.Duration(sessions.DefaultIdleTimeout))
	}
	if cfg.CookieName == "" {
		cfg.CookieName = sessionshttp.DefaultCookieName
	}
	if cfg.provider() == ProviderDatabase {
		cfg.SweepInterval = cfgnorm.EnsureSweepInterval(cfg.SweepInterval, DefaultSweepInterval)
	}

	scheduledjob.EnsureDefaults(&cfg.SweepJob, DefaultSweepInterval, DefaultSweepJobLeaseTTL)
}

// ValidateWithContext validates a Config struct.
//
// The sub-config for a provider that was not selected is skipped rather than
// merely unguarded: ozzo validates any non-nil pointer to a Validatable once a
// field's rules have run, and `env:",init"` leaves every sub-config populated.
// Validating the cache's rules under the database provider would make a
// perfectly good database configuration unloadable.
func (cfg *Config) ValidateWithContext(ctx context.Context) error {
	return validation.ValidateStructWithContext(ctx, cfg,
		validation.Field(&cfg.Provider, validation.In(ProviderCache, ProviderDatabase)),
		validation.Field(&cfg.Cache,
			validation.Skip.When(cfg.provider() != ProviderCache),
			validation.By(func(any) error { return cfg.Cache.ValidateWithContext(ctx) })),
		validation.Field(&cfg.Database,
			validation.Skip.When(cfg.provider() != ProviderDatabase),
			validation.By(func(any) error { return cfg.Database.ValidateWithContext(ctx) })),
		validation.Field(&cfg.AbsoluteTimeout, validation.Min(time.Duration(0))),
		validation.Field(&cfg.IdleTimeout, validation.Min(time.Duration(0))),
		validation.Field(&cfg.TouchInterval, validation.Min(time.Duration(0))),
		validation.Field(&cfg.SweepInterval, cfgnorm.SweepIntervalRule),
		validation.Field(&cfg.SweepJob, validation.By(func(any) error {
			return scheduledjob.Validate(ctx, &cfg.SweepJob)
		})),
	)
}

// provider normalizes the configured provider name, so that trailing whitespace
// out of an environment file is not a different provider.
func (cfg *Config) provider() string {
	return strings.TrimSpace(strings.ToLower(cfg.Provider))
}

// storeOptions renders the Config's expiry settings as store options, ahead of
// whatever the caller passed.
func (cfg *Config) storeOptions(o *options) []sessions.Option {
	opts := []sessions.Option{
		sessions.WithAbsoluteTimeout(cfg.AbsoluteTimeout.Duration()),
		// Dereferenced after EnsureDefaults, so a nil here is a caller that
		// reached this method some other way; zero is the disabled idle
		// timeout, which is exactly what the store reads it as.
		sessions.WithIdleTimeout(time.Duration(pointer.Dereference(cfg.IdleTimeout))),
		sessions.WithLogger(o.logger),
		sessions.WithTracerProvider(o.tracerProvider),
		sessions.WithMetricsProvider(o.metricsProvider),
	}

	// Applied only when configured, because zero is a meaningful touch interval
	// — refresh on every read — and nil rather than zero is now what "unset"
	// looks like. Leaving the option off is what lets the store apply its own
	// default, which it clamps to the idle window; passing a zero through is a
	// deployment overriding that.
	if cfg.TouchInterval != nil {
		opts = append(opts, sessions.WithTouchInterval(time.Duration(*cfg.TouchInterval)))
	}

	return append(opts, o.store...)
}

// NewStore builds a session Store for T from configuration.
//
// T must be supplied explicitly — NewStore[Principal](...) — because this
// constructor builds the backend itself, so nothing in the argument list
// mentions T. That single annotation is the whole cost: sessions.Option carries
// no type parameter, so the options passed here need none.
//
// db is required only when the provider is database; pass nil otherwise.
func NewStore[T any](ctx context.Context, cfg *Config, db database.Client, opts ...Option) (sessions.Store[T], error) {
	if cfg == nil {
		return nil, errors.ErrNilInputParameter
	}

	o := newOptions(opts)

	cfg.EnsureDefaults()

	if err := cfg.ValidateWithContext(ctx); err != nil {
		return nil, errors.Wrap(err, "validating sessions config")
	}

	backend, err := newBackend[T](ctx, cfg, db, o)
	if err != nil {
		return nil, err
	}

	store, err := sessions.NewStore(backend, cfg.storeOptions(o)...)
	if err != nil {
		return nil, err
	}

	return store, nil
}

// newBackend selects and builds the storage the configured provider names.
//
// An unrecognized provider is an error rather than a working-looking default.
// Falling back to the memory cache would produce a service that signs users in,
// signs them out again on the next request that lands on another replica, and
// looks configured the whole time.
func newBackend[T any](
	ctx context.Context,
	cfg *Config,
	db database.Client,
	o *options,
) (sessions.Backend[T], error) {
	// Every branch builds into backend and returns it only once err is known to
	// be nil. sessions/database.NewBackend hands back a *database.Backend[T],
	// and returning it straight through would convert a nil pointer into a
	// non-nil sessions.Backend[T] on the error path — a value that passes a
	// caller's nil check and panics on the first Get. The cache branch is
	// written the same way even though its constructor still returns the
	// interface, so that narrowing it to a concrete type does not quietly
	// reintroduce the trap here.
	var (
		backend sessions.Backend[T]
		err     error
	)

	switch cfg.provider() {
	case ProviderCache:
		// cacheErr rather than the err above: this one is returned on the spot,
		// and := here would shadow err for the rest of the case, leaving the
		// backend assignment below writing to a variable nothing reads.
		c, cacheErr := cachecfg.NewCache[sessions.Record[T]](ctx, &cfg.Cache,
			cachecfg.WithLogger(o.logger),
			cachecfg.WithTracerProvider(o.tracerProvider),
			cachecfg.WithMetricsProvider(o.metricsProvider))
		if cacheErr != nil {
			return nil, errors.Wrap(cacheErr, "building session cache")
		}

		backend, err = sessionscache.NewBackend(c, append([]sessionscache.Option{
			sessionscache.WithLogger(o.logger),
			sessionscache.WithTracerProvider(o.tracerProvider),
		}, o.cacheBackend...)...)
	case ProviderDatabase:
		backend, err = sessionsdatabase.NewBackend[T](&cfg.Database, db, append([]sessionsdatabase.Option{
			sessionsdatabase.WithLogger(o.logger),
			sessionsdatabase.WithTracerProvider(o.tracerProvider),
			sessionsdatabase.WithMetricsProvider(o.metricsProvider),
			// Bound to the caller's context: the sweep stops when whatever
			// scope owns this store does.
			sessionsdatabase.WithSweeper(ctx, pointer.Dereference(cfg.SweepInterval).Duration()),
		}, o.databaseBackend...)...)
	default:
		return nil, errors.Wrapf(errors.ErrUnknownProvider, "session provider %q", cfg.Provider)
	}

	if err != nil {
		return nil, err
	}

	return backend, nil
}

// NewManager builds a cookie-bound session manager for T from configuration.
//
// The cookie manager is a dependency rather than something built from this
// Config: cookie signing keys, domain, and SameSite policy belong to the
// application and are shared with every other cookie it sets, so configuring
// them a second time here would be a second place for them to be wrong.
//
// db is required only when the provider is database; pass nil otherwise.
func NewManager[T any](
	ctx context.Context,
	cfg *Config,
	db database.Client,
	cookieManager cookies.Manager,
	opts ...Option,
) (*sessionshttp.Manager[T], error) {
	if cfg == nil {
		return nil, errors.ErrNilInputParameter
	}

	o := newOptions(opts)

	store, err := NewStore[T](ctx, cfg, db, opts...)
	if err != nil {
		return nil, err
	}

	return sessionshttp.NewManager(store, cookieManager, append([]sessionshttp.Option{
		sessionshttp.WithCookieName(cfg.CookieName),
		sessionshttp.WithLogger(o.logger),
		sessionshttp.WithTracerProvider(o.tracerProvider),
	}, o.manager...)...)
}
