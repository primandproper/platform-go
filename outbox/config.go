package outbox

import (
	"context"
	"time"

	primitivesconfig "github.com/primandproper/primitives-go/v3/config"
	"github.com/primandproper/primitives-go/v3/database/dialect"
	platformerrors "github.com/primandproper/primitives-go/v3/errors"
	retrycfg "github.com/primandproper/primitives-go/v3/retry/config"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

const (
	// DefaultBatchSize is how many messages one cycle claims.
	DefaultBatchSize = 100
	// DefaultPollInterval is how often the relay looks for work.
	DefaultPollInterval = time.Second
	// DefaultLeaseDuration is how long a claim is held before another relay may
	// reclaim the message. It must comfortably exceed the time to publish a
	// batch, or two relays will publish the same message concurrently.
	DefaultLeaseDuration = 30 * time.Second
	// DefaultRetention is how long published rows are kept before reaping.
	DefaultRetention = 24 * time.Hour
	// DefaultQuarantineRetention is how long quarantined rows are kept before
	// reaping, and it is a month against the published horizon's day.
	//
	// The two windows are keeping different things for different reasons. A
	// published row was delivered, and it is kept only long enough that a
	// duplicate or a gap can be investigated while somebody still remembers the
	// incident. A quarantined row was never delivered at all, so reaping it
	// discards the event permanently — and the operator who is going to decide
	// what to do about it learns of it from an alarm on
	// outbox_messages_quarantined, which fires on a working day rather than
	// within a working day. The window is what that person has.
	DefaultQuarantineRetention = 30 * 24 * time.Hour
	// DefaultReapInterval is how often the reaper runs.
	DefaultReapInterval = 5 * time.Minute
	// DefaultReapBatchSize caps one reap, so a large backlog is removed over
	// several passes instead of one long-running DELETE.
	DefaultReapBatchSize = 1000
	// DefaultQuarantineLimit is how many messages Relay.Quarantined returns when
	// the caller names no limit of its own. It is a page for somebody reading,
	// not a batch for something draining, which is why it is not BatchSize.
	DefaultQuarantineLimit = 100
	// DefaultMinWakeInterval is the floor between two wake-driven cycles. It
	// only bites during a burst: a wake that arrives when the last cycle is
	// already older than this runs immediately, which is the ordinary case and
	// the whole point of a wakeup.
	DefaultMinWakeInterval = 100 * time.Millisecond
)

// ClaimMode selects how the relay takes ownership of messages.
type ClaimMode string

const (
	// ClaimSkipLocked claims with FOR UPDATE SKIP LOCKED, so several relays can
	// run at once without contending. Requires Postgres or MySQL.
	ClaimSkipLocked ClaimMode = "skip_locked"
	// ClaimLease claims with a lease alone: the select takes no row lock, and
	// the claim leases a row only while it is still free and reads back what it
	// won. Correct everywhere, on any number of relays — and the only option on
	// SQLite.
	//
	// Correct is not the same as fast. Relays here contend rather than skip:
	// several of them read the same batch, one wins it, and the others publish
	// nothing that cycle. Some servers go further than handing the loser an
	// empty claim — MariaDB refuses the losing transaction outright, which the
	// relay reports as a failed claim and its next cycle retries. Nothing is
	// lost either way, and a fleet on Postgres or MySQL still wants
	// ClaimSkipLocked, where the losers take a different batch instead of a
	// second run at this one.
	ClaimLease ClaimMode = "lease"
)

// Valid reports whether m is a known claim mode.
func (m ClaimMode) Valid() bool {
	return m == ClaimSkipLocked || m == ClaimLease
}

// RelayConfig configures a Relay.
//
// There is deliberately no Dialect field. The SQL a relay emits has to match
// the database it runs against, and a config that names the dialect separately
// makes the mismatch representable — so NewRelay reads it from the
// database.Client instead, which is the one thing that cannot be wrong about
// its own dialect.
type RelayConfig struct {
	// TablePrefix is the namespace the outbox table carries. Empty renders
	// outbox_messages; "app" renders app_outbox_messages.
	TablePrefix string `env:"TABLE_PREFIX" json:"tablePrefix,omitempty" yaml:"tablePrefix,omitempty"`
	// table is TablePrefix resolved to a full name, filled by EnsureDefaults so
	// every query builder below reads one already-qualified string.
	table string
	// ClaimMode selects lease-only or SKIP LOCKED claiming.
	ClaimMode ClaimMode `env:"CLAIM_MODE" json:"claimMode,omitempty" yaml:"claimMode,omitempty"`
	// NotifyChannel makes the Writer emit a payload-free pg_notify on this
	// channel inside the caller's transaction, so a relay listening on it wakes
	// the moment the enqueue commits instead of on the next poll.
	//
	// Empty — the default — emits nothing at all, and the SQL running inside
	// every caller's transaction is unchanged. It is Postgres-only, and a
	// channel configured on any other dialect is refused at construction rather
	// than ignored.
	//
	// The Relay does not read this. Nothing in this package speaks LISTEN: a
	// wakeup arrives as a bare channel through WithRelayWakeup, which
	// database/postgres/pgnotify is one way to fill.
	NotifyChannel string `env:"NOTIFY_CHANNEL" json:"notifyChannel,omitempty" yaml:"notifyChannel,omitempty"`
	// Backoff drives the retry schedule for messages that fail to publish.
	// MaxAttempts is the quarantine threshold.
	Backoff retrycfg.Config `envPrefix:"BACKOFF_" json:"backoff,omitzero" yaml:"backoff,omitempty"`
	// BatchSize is how many messages one cycle claims.
	BatchSize int `env:"BATCH_SIZE" json:"batchSize,omitempty" yaml:"batchSize,omitempty"`
	// PollInterval is how often the relay looks for work.
	PollInterval primitivesconfig.Duration `env:"POLL_INTERVAL" json:"pollInterval,omitempty" yaml:"pollInterval,omitempty"`
	// LeaseDuration is how long a claim is held before it can be reclaimed.
	LeaseDuration primitivesconfig.Duration `env:"LEASE_DURATION" json:"leaseDuration,omitempty" yaml:"leaseDuration,omitempty"`
	// Retention is how long published rows are kept before reaping.
	Retention primitivesconfig.Duration `env:"RETENTION" json:"retention,omitempty" yaml:"retention,omitempty"`
	// QuarantineRetention is how long quarantined rows are kept before reaping.
	//
	// It is separate from Retention, and it is meant to be much longer: reaping
	// a quarantined row discards an event nobody ever received. Nothing here
	// refuses a shorter one — an operator who has decided their quarantine is
	// noise may say so — but a deployment that sets this below Retention has
	// asked for its undelivered events to be destroyed before its delivered
	// ones.
	QuarantineRetention primitivesconfig.Duration `env:"QUARANTINE_RETENTION" json:"quarantineRetention,omitempty" yaml:"quarantineRetention,omitempty"`
	// ReapInterval is how often the reaper runs.
	ReapInterval primitivesconfig.Duration `env:"REAP_INTERVAL" json:"reapInterval,omitempty" yaml:"reapInterval,omitempty"`
	// ReapBatchSize caps how many rows one reap deletes.
	ReapBatchSize int `env:"REAP_BATCH_SIZE" json:"reapBatchSize,omitempty" yaml:"reapBatchSize,omitempty"`
	// MinWakeInterval floors the rate of wake-driven cycles, so that a table
	// taking thousands of inserts a second cannot drive thousands of relay
	// cycles a second. It is inert without WithRelayWakeup.
	MinWakeInterval primitivesconfig.Duration `env:"MIN_WAKE_INTERVAL" json:"minWakeInterval,omitempty" yaml:"minWakeInterval,omitempty"`
}

var _ validation.ValidatableWithContext = (*RelayConfig)(nil)

// EnsureDefaults fills unset knobs with the package defaults.
//
// The claim mode defaults to SKIP LOCKED here and is narrowed later by
// resolveForDialect, once NewRelay has read the dialect off the client: a
// dialect without SKIP LOCKED is forced to ClaimLease.
func (cfg *RelayConfig) EnsureDefaults() {
	cfg.table = tableFor(cfg.TablePrefix)
	if cfg.ClaimMode == "" {
		cfg.ClaimMode = ClaimSkipLocked
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = DefaultBatchSize
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = primitivesconfig.Duration(DefaultPollInterval)
	}
	if cfg.LeaseDuration <= 0 {
		cfg.LeaseDuration = primitivesconfig.Duration(DefaultLeaseDuration)
	}
	if cfg.Retention <= 0 {
		cfg.Retention = primitivesconfig.Duration(DefaultRetention)
	}
	if cfg.QuarantineRetention <= 0 {
		cfg.QuarantineRetention = primitivesconfig.Duration(DefaultQuarantineRetention)
	}
	if cfg.ReapInterval <= 0 {
		cfg.ReapInterval = primitivesconfig.Duration(DefaultReapInterval)
	}
	if cfg.ReapBatchSize <= 0 {
		cfg.ReapBatchSize = DefaultReapBatchSize
	}
	if cfg.MinWakeInterval <= 0 {
		cfg.MinWakeInterval = primitivesconfig.Duration(DefaultMinWakeInterval)
	}

	cfg.Backoff = cfg.Backoff.WithDefaults()
}

// ValidateWithContext validates a RelayConfig.
func (cfg *RelayConfig) ValidateWithContext(ctx context.Context) error {
	return validation.ValidateStructWithContext(ctx, cfg,
		validation.Field(&cfg.ClaimMode, validation.Required, validation.By(func(any) error {
			if !cfg.ClaimMode.Valid() {
				return platformerrors.Wrapf(ErrInvalidClaimMode, "claim mode %q", cfg.ClaimMode)
			}

			return nil
		})),
		validation.Field(&cfg.BatchSize, validation.Required, validation.Min(1)),
		validation.Field(&cfg.PollInterval, validation.Required, validation.Min(time.Millisecond)),
		validation.Field(&cfg.LeaseDuration, validation.Required, validation.Min(time.Second)),
		validation.Field(&cfg.Retention, validation.Required, validation.Min(time.Minute)),
		validation.Field(&cfg.QuarantineRetention, validation.Required, validation.Min(time.Minute)),
		validation.Field(&cfg.ReapInterval, validation.Required, validation.Min(time.Second)),
		validation.Field(&cfg.ReapBatchSize, validation.Required, validation.Min(1)),
		validation.Field(&cfg.MinWakeInterval, validation.Required, validation.Min(time.Millisecond)),
	)
}

// resolveForDialect narrows the claim mode to what d can actually do, and
// reports a dialect this package cannot emit SQL for.
//
// It is separate from EnsureDefaults because the dialect is not the config's to
// know: NewRelay reads it from the database.Client and applies it here.
func (cfg *RelayConfig) resolveForDialect(d dialect.Dialect) error {
	if !d.Valid() {
		return platformerrors.Wrapf(dialect.ErrUnsupported, "outbox dialect %q", d)
	}

	// Only the SKIP LOCKED mode is downgraded. Rewriting any other value would
	// also rewrite a typo, hiding it from the validation that runs next.
	if cfg.ClaimMode == ClaimSkipLocked && !d.SupportsSkipLocked() {
		cfg.ClaimMode = ClaimLease
	}

	return nil
}
