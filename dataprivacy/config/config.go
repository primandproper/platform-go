/*
Package dataprivacycfg assembles the data privacy machinery from environment
configuration: the Store every part shares, the Service applications submit
through, the Fulfiller that does the work, and the Sweeper that expires.

All four read one Config, so the dialect and table prefix the Service writes to
are by construction the ones the Fulfiller reads and the Sweeper expires.

There is no worker here, and that is the point of the port onto operations. The
loop that used to claim, lease, retry, and back off privacy requests is an
operations.Worker now, configured in operations/config and shared with every
other long-running thing in the application. What this package builds is the two
runners that worker calls, and the Service that starts operations for it.

The registry is not configured here either. Which domains hold data about a
person is Go code — a set of interface implementations — and there is no useful
way to express it in the environment. It is passed explicitly to NewFulfiller,
and privacyadapters is what fills one: every adapter this module ships, in one
call, out of the stores and resolvers a deployment already has. It lives at the
module root rather than here so that a consumer wiring the privacy tables does
not link ten domain packages to do it.

RegisterAuditEraser is the exception and stays one. "Does this deployment erase
its own audit records" is a policy question with a different answer per
jurisdiction and no store behind it, which makes it the one privacy registration
an environment variable genuinely can express. A deployment takes it or
privacyadapters' AuditErasureAdapter, not both, because the second registration
of a key is an error.

The compressor and the encryptor go the same way, for the same reason. They are
WithCompressor and WithEncryptor: NewFulfiller writes artifacts with them and
NewService reads artifacts back with them, out of one option slice, so a wiring
site cannot hand the writer and the reader different codecs.

Whether artifacts are encrypted is therefore not configured as a flag. It is
whether there is an encryptor — something this package can look at, rather than
a claim a deployment states separately and then has to keep true.

The encryptor, and the bucket artifacts are written to, can be configured, in
the Artifacts block. NewArtifactStorage builds what it names and
RegisterArtifactStorage hands the result to every constructor here, so a
deployment that keeps its exports in a bucket of their own, sealed under a
keyring of their own, says so in configuration rather than assembling an upload
manager and an encryptor by hand and threading both through.
*/
package dataprivacycfg

import (
	"context"

	"github.com/primandproper/platform-go/v16/audit"
	"github.com/primandproper/platform-go/v16/dataprivacy"
	"github.com/primandproper/platform-go/v16/dataprivacy/auditerasure"
	"github.com/primandproper/platform-go/v16/operations"

	"github.com/primandproper/primitives-go/v3/config/cfgnorm"
	"github.com/primandproper/primitives-go/v3/database"
	"github.com/primandproper/primitives-go/v3/database/dialect"
	"github.com/primandproper/primitives-go/v3/errors"
	"github.com/primandproper/primitives-go/v3/uploads"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

// Config assembles a dataprivacy Store, Service, Fulfiller, and Sweeper.
type Config struct {
	_ struct{} `json:"-" yaml:"-"`

	// Artifacts says where export artifacts are kept and what they are sealed
	// with, where that is not the application's own uploads and keyring. See
	// ArtifactsConfig.
	Artifacts *ArtifactsConfig `env:",init" envPrefix:"ARTIFACTS_" json:"artifacts,omitempty" yaml:"artifacts,omitempty"`

	// Dialect selects the SQL emitted; it must match the database.Client.
	Dialect dialect.Dialect `env:"DIALECT" json:"dialect,omitempty" yaml:"dialect,omitempty"`

	// TablePrefix names the request table. It must match the prefix the
	// migrations were rendered with. Defaults to
	// dataprivacy.DefaultTablePrefix.
	TablePrefix string `env:"TABLE_PREFIX" json:"tablePrefix,omitempty" yaml:"tablePrefix,omitempty"`

	// AuditErasure configures the audit log's own eraser.
	AuditErasure AuditErasureConfig `env:",init" envPrefix:"AUDIT_ERASURE_" json:"auditErasure,omitzero" yaml:"auditErasure,omitempty"`

	// Fulfiller carries the two runners' knobs.
	Fulfiller dataprivacy.FulfillerConfig `env:",init" envPrefix:"FULFILLER_" json:"fulfiller,omitzero" yaml:"fulfiller,omitempty"`

	// Service carries the request state machine's timings.
	Service dataprivacy.ServiceConfig `env:",init" envPrefix:"SERVICE_" json:"service,omitzero" yaml:"service,omitempty"`

	// Sweeper carries the expiry and retention knobs.
	Sweeper dataprivacy.SweeperConfig `env:",init" envPrefix:"SWEEPER_" json:"sweeper,omitzero" yaml:"sweeper,omitempty"`
}

// AuditErasureConfig configures whether, and how, an erasure touches the audit
// log.
//
// It is a config section rather than a plain registration because "do we erase
// our own audit records about this person" is a policy question with a
// different answer per jurisdiction and per deployment, and it should be
// answerable by an operator without a code change.
type AuditErasureConfig struct {
	// TablePrefix is the prefix the audit tables carry. Defaults to
	// audit.DefaultTablePrefix, and must match the audit Recorder's.
	TablePrefix string `env:"TABLE_PREFIX" json:"tablePrefix,omitempty" yaml:"tablePrefix,omitempty"`

	// RetentionBasis is the wording recorded against audit entries that cannot
	// be removed. Defaults to auditerasure.DefaultRetentionBasis.
	RetentionBasis string `env:"RETENTION_BASIS" json:"retentionBasis,omitempty" yaml:"retentionBasis,omitempty"`

	// Disabled stops the audit eraser being registered, leaving the audit log
	// entirely untouched by an erasure.
	//
	// The polarity is deliberate: an erasure that silently skipped a store of
	// personal data would be the more surprising default, so the eraser is on
	// unless an operator turns it off. Turning it off is the right call where
	// retention of audit records is mandatory, and the whole reason this is a
	// configuration flag rather than a code change.
	//
	// Note what "on" does and does not mean. The eraser deletes whole audit
	// scopes belonging to the subject and reports everything else as retained —
	// it never deletes entries from the middle of a chain, because that would
	// make audit.Reader.Verify report tampering for the rest of that scope's
	// history. See the dataprivacy/auditerasure package documentation.
	Disabled bool `env:"DISABLED" json:"disabled,omitempty" yaml:"disabled,omitempty"`
}

var _ validation.ValidatableWithContext = (*Config)(nil)

// EnsureDefaults fills in zero fields.
func (cfg *Config) EnsureDefaults() {
	if cfg.TablePrefix == "" {
		cfg.TablePrefix = dataprivacy.DefaultTablePrefix
	}

	if cfg.AuditErasure.TablePrefix == "" {
		cfg.AuditErasure.TablePrefix = audit.DefaultTablePrefix
	}

	if cfg.AuditErasure.RetentionBasis == "" {
		cfg.AuditErasure.RetentionBasis = auditerasure.DefaultRetentionBasis
	}

	cfg.Service.EnsureDefaults()
	cfg.Fulfiller.EnsureDefaults()
	cfg.Sweeper.EnsureDefaults()
}

// ValidateWithContext validates a Config.
//
// The nested configs are validated through validation.By closures because ozzo
// dereferences a struct-value field before checking ValidatableWithContext, so
// they would otherwise be skipped.
//
// Artifacts is released first when env parsing allocated it and nothing was
// put in it, so that a present block means somebody configured one.
func (cfg *Config) ValidateWithContext(ctx context.Context) error {
	if err := cfgnorm.UnconfiguredToNil(cfg); err != nil {
		return err
	}

	return validation.ValidateStructWithContext(ctx, cfg,
		validation.Field(&cfg.Dialect, validation.Required, validation.By(func(any) error {
			if !cfg.Dialect.Valid() {
				return errors.Wrapf(dialect.ErrUnsupported, "dataprivacy dialect %q", cfg.Dialect)
			}

			return nil
		})),
		validation.Field(&cfg.Service, validation.By(func(any) error {
			return cfg.Service.ValidateWithContext(ctx)
		})),
		validation.Field(&cfg.Fulfiller, validation.By(func(any) error {
			return cfg.Fulfiller.ValidateWithContext(ctx)
		})),
		validation.Field(&cfg.Sweeper, validation.By(func(any) error {
			return cfg.Sweeper.ValidateWithContext(ctx)
		})),
		validation.Field(&cfg.Artifacts),
	)
}

// prepare fills defaults and validates, which every constructor below does
// first and identically.
func (cfg *Config) prepare(ctx context.Context) error {
	if cfg == nil {
		return errors.ErrNilInputParameter
	}

	cfg.EnsureDefaults()

	if err := cfg.ValidateWithContext(ctx); err != nil {
		return errors.Wrap(err, "validating dataprivacy config")
	}

	return nil
}

// NewStore builds the Store every part shares. client must be the database
// holding the request table.
//
// Explicit options run after the config-derived ones, so a caller can still
// override anything.
func NewStore(
	ctx context.Context,
	cfg *Config,
	client database.Client,
	opts ...Option,
) (dataprivacy.Store, error) {
	o := newOptions(opts)
	logger, tracerProvider, metricsProvider := o.logger, o.tracerProvider, o.metricsProvider

	if err := cfg.prepare(ctx); err != nil {
		return nil, err
	}

	base := []dataprivacy.SQLStoreOption{dataprivacy.WithTablePrefix(cfg.TablePrefix)}

	if logger != nil {
		base = append(base, dataprivacy.WithStoreLogger(logger))
	}
	if tracerProvider != nil {
		base = append(base, dataprivacy.WithStoreTracerProvider(tracerProvider))
	}
	if metricsProvider != nil {
		base = append(base, dataprivacy.WithStoreMetricsProvider(metricsProvider))
	}

	store, err := dataprivacy.NewSQLStore(client, append(base, o.store...)...)
	if err != nil {
		return nil, err
	}

	return store, nil
}

// NewService builds the Service applications submit through.
//
// ops must be an operations Service over a registry this package's kinds are
// registered in — see NewFulfiller and dataprivacy.Fulfiller.Register — because
// starting an operation resolves its kind at submission.
//
// Explicit options run after the config-derived ones, so a caller can still
// override anything.
func NewService(
	ctx context.Context,
	cfg *Config,
	client database.Client,
	store dataprivacy.Store,
	ops operations.Service,
	opts ...Option,
) (dataprivacy.Service, error) {
	o := newOptions(opts)
	logger, tracerProvider, metricsProvider := o.logger, o.tracerProvider, o.metricsProvider

	if err := cfg.prepare(ctx); err != nil {
		return nil, err
	}

	var base []dataprivacy.ServiceOption
	if o.compressor != nil {
		base = append(base, dataprivacy.WithServiceCompressor(o.compressor))
	}
	if o.encryptor != nil {
		base = append(base, dataprivacy.WithServiceDecryptor(o.encryptor))
	}
	if logger != nil {
		base = append(base, dataprivacy.WithServiceLogger(logger))
	}
	if tracerProvider != nil {
		base = append(base, dataprivacy.WithServiceTracerProvider(tracerProvider))
	}
	if metricsProvider != nil {
		base = append(base, dataprivacy.WithServiceMetricsProvider(metricsProvider))
	}

	svc, err := dataprivacy.NewService(ctx, &cfg.Service, client, store, ops, append(base, o.service...)...)
	if err != nil {
		return nil, err
	}

	return svc, nil
}

// NewFulfiller builds the Fulfiller behind this package's operation kinds, and
// registers them into registry so an operations.Worker over the same registry
// can run them.
//
// Registering here rather than leaving it to the caller is what keeps the two
// halves of the wiring from drifting: a Fulfiller nobody registered is a set of
// runners nothing calls, and the symptom is a queue of operations failing with
// operations.CodeUnknownKind.
//
// domains is a required argument rather than a config field: which domains hold
// data about a person is Go code. uploader may be nil for an erasure-only
// deployment.
//
// Whether a completion notification may carry a download link is read off
// [WithEncryptor] rather than declared beside it. An encrypted artifact is
// ciphertext to whoever follows the link, so the signer declines exactly where
// Service.Download refuses. This constructor never encrypts anything — it only
// needs to know — but it is handed the encryptor rather than a boolean about
// one, because the two cannot then disagree.
func NewFulfiller(
	ctx context.Context,
	cfg *Config,
	client database.Client,
	store dataprivacy.Store,
	domains *dataprivacy.Registry,
	registry *operations.Registry,
	uploader uploads.UploadManager,
	opts ...Option,
) (*dataprivacy.Fulfiller, error) {
	o := newOptions(opts)
	logger, tracerProvider, metricsProvider := o.logger, o.tracerProvider, o.metricsProvider

	if err := cfg.prepare(ctx); err != nil {
		return nil, err
	}

	var base []dataprivacy.FulfillerOption
	if o.compressor != nil {
		base = append(base, dataprivacy.WithFulfillerCompressor(o.compressor))
	}
	if o.encryptor != nil {
		base = append(base, dataprivacy.WithFulfillerEncryptor(o.encryptor))
	}

	if uploader != nil {
		// Wired here so a completion notification carries a working link
		// without the caller assembling the signer by hand — and so its TTL is
		// by construction the one Service.Download would have used.
		base = append(base,
			dataprivacy.WithFulfillerUploadManager(uploader),
			dataprivacy.WithFulfillerURLSigner(dataprivacy.NewArtifactURLSigner(
				uploader, cfg.Service.SignedURLTTL.Duration(), o.encryptor != nil, o.urlSigner...,
			)),
		)
	}

	if logger != nil {
		base = append(base, dataprivacy.WithFulfillerLogger(logger))
	}
	if tracerProvider != nil {
		base = append(base, dataprivacy.WithFulfillerTracerProvider(tracerProvider))
	}
	if metricsProvider != nil {
		base = append(base, dataprivacy.WithFulfillerMetricsProvider(metricsProvider))
	}

	fulfiller, err := dataprivacy.NewFulfiller(ctx, &cfg.Fulfiller, client, store, domains,
		append(base, o.fulfiller...)...)
	if err != nil {
		return nil, err
	}

	if err = fulfiller.Register(registry); err != nil {
		return nil, err
	}

	return fulfiller, nil
}

// NewSweeper builds the Sweeper. Register its Job with a jobs.Scheduler; see
// dataprivacy.Sweeper.Job.
func NewSweeper(
	ctx context.Context,
	cfg *Config,
	store dataprivacy.Store,
	uploader uploads.UploadManager,
	opts ...Option,
) (*dataprivacy.Sweeper, error) {
	o := newOptions(opts)
	logger, tracerProvider, metricsProvider := o.logger, o.tracerProvider, o.metricsProvider

	if err := cfg.prepare(ctx); err != nil {
		return nil, err
	}

	base := []dataprivacy.SweeperOption{dataprivacy.WithSweeperUploadManager(uploader)}
	if logger != nil {
		base = append(base, dataprivacy.WithSweeperLogger(logger))
	}
	if tracerProvider != nil {
		base = append(base, dataprivacy.WithSweeperTracerProvider(tracerProvider))
	}
	if metricsProvider != nil {
		base = append(base, dataprivacy.WithSweeperMetricsProvider(metricsProvider))
	}

	return dataprivacy.NewSweeper(ctx, &cfg.Sweeper, store, append(base, o.sweeper...)...)
}

// RegisterAuditEraser registers the audit log's eraser into registry unless
// AuditErasure.Disabled is set.
//
// It returns whether it registered, so a caller can log which way the policy
// went. "Did this deployment erase audit records" is a question that gets asked
// long after the deployment, and a boolean in a config file somewhere is a poor
// place to have recorded the answer.
//
// resolve names the chains a subject's erasure deletes, and is required
// whenever the eraser is registered: the environment says whether this
// deployment erases its own audit records, and only the code that decided how
// entries are filed can say which records are a subject's. A deployment
// filing by subject takes it from privacyadapters.AuditScopeResolvers; one
// scoping entries per user passes auditerasure.SubjectScope. A disabled eraser
// needs none, and resolve may be nil then.
//
// Options for the eraser itself travel as WithAuditEraserOptions, like every
// other pass-through in this package: the variadic slot is this package's own
// Option type, so one wiring site's option slice is the one every constructor
// here takes.
func RegisterAuditEraser(
	ctx context.Context,
	cfg *Config,
	registry *dataprivacy.Registry,
	resolve dataprivacy.ExecutorScopeResolver,
	opts ...Option,
) (bool, error) {
	o := newOptions(opts)

	if err := cfg.prepare(ctx); err != nil {
		return false, err
	}

	if cfg.AuditErasure.Disabled {
		return false, nil
	}

	if registry == nil {
		return false, errors.Wrap(errors.ErrNilInputParameter, "nil dataprivacy registry")
	}

	base := []auditerasure.Option{
		auditerasure.WithRetentionBasis(cfg.AuditErasure.RetentionBasis),
		auditerasure.WithTablePrefix(cfg.AuditErasure.TablePrefix),
	}

	eraser, err := auditerasure.New(cfg.Dialect, resolve, append(base, o.auditEraser...)...)
	if err != nil {
		return false, errors.Wrap(err, "building dataprivacy audit eraser")
	}

	if err = registry.RegisterEraser(auditerasure.DefaultKey, eraser); err != nil {
		return false, errors.Wrap(err, "registering dataprivacy audit eraser")
	}

	return true, nil
}
