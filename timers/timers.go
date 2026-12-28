package timers

import (
	"context"
	"fmt"
	"time"

	"github.com/primandproper/platform-go/v15/timers/internal/timersdb"
	"github.com/primandproper/platform-go/v15/timers/internal/timerssplitdb"

	"github.com/primandproper/primitives-go/v3/clock"
	"github.com/primandproper/primitives-go/v3/database"
	"github.com/primandproper/primitives-go/v3/database/ddl"
	"github.com/primandproper/primitives-go/v3/database/dialect"
	"github.com/primandproper/primitives-go/v3/database/postgres/pgretry"
	platformerrors "github.com/primandproper/primitives-go/v3/errors"
	"github.com/primandproper/primitives-go/v3/identifiers"
	"github.com/primandproper/primitives-go/v3/observability"
	"github.com/primandproper/primitives-go/v3/observability/metrics"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// serviceName names the loggers, spans, and metrics this package emits.
const serviceName = "timers"

// Observability keys for this package's spans and log fields. Declared once so
// that a field set on a span and the same field logged alongside it cannot
// drift apart, and so the timers. prefix is applied uniformly — an
// un-namespaced attribute name collides with every other component writing to
// the same trace.
const (
	setNameKey       = "timers.set"
	timerCountKey    = "timers.timer_count"
	claimedKey       = "timers.claimed"
	reclaimedKey     = "timers.reclaimed"
	fencedKey        = "timers.fenced"
	claimLimitKey    = "timers.claim_limit"
	leaseKey         = "timers.lease"
	attemptKey       = "timers.attempt"
	outstandingKey   = "timers.outstanding"
	dueKey           = "timers.due"
	oldestDueKey     = "timers.oldest_due_lateness_seconds"
	cancelledKey     = "timers.cancelled"
	reapedKey        = "timers.reaped"
	nextDueKey       = "timers.next_due"
	notifyChannelKey = "timers.notify_channel"
)

// microsPerMilli converts the microsecond-resolution latency this package
// measures into the milliseconds every other histogram in the module reports.
const microsPerMilli = 1000.0

// Timer is one durable one-shot schedule.
type Timer[K comparable] struct {
	// RunAt is when the timer is meant to fire, as an absolute instant. It is
	// required; the zero time is rejected rather than read as "now".
	//
	// An absolute instant, rather than the offset a work queue takes, is the
	// whole distinction this package draws. "Three days from now" evaluated in
	// one process and stored as an offset is anchored to that process's clock at
	// that moment; "2026-08-10T09:00:00Z" means the same thing to every process
	// that reads it, forever, including the ones that restart in between.
	//
	// Whether that instant has arrived is the database's to decide, always.
	// The caller's clock chooses the instant; it never gets a vote on when the
	// instant is reached.
	//
	// It is stored rounded up to the database's precision — the microsecond on
	// Postgres and MySQL, the millisecond on SQLite — so a timer never fires
	// before the instant it names, and Due.RunAt is the stored instant.
	RunAt time.Time

	// Key names the timer. It is the row's identity: scheduling the same key
	// twice moves one timer rather than creating two.
	Key K

	// Payload is handed back to whoever fires the timer, unchanged, and is
	// optional.
	//
	// A work queue has no payload column on the reasoning that the consumer
	// already knows how to turn a key into work. A timer is different often
	// enough to earn one: the thing it fires about frequently has no durable row
	// to key into — an abandoned checkout, an unaccepted invitation, an
	// escalation that exists only as a decision somebody made — so without a
	// payload the caller has to invent a table to hold the context, which is the
	// table this package is supposed to be.
	//
	// It is opaque bytes rather than a generic type parameter. The set is
	// already generic over its key, and making it generic over the payload too
	// would put a second encoding contract in the primary key's schema for the
	// benefit of callers who can reach encoding directly.
	//
	// Nil and empty are stored distinctly and come back as they went in.
	// MaxPayloadSize bounds it.
	Payload []byte
}

// Due is one leased firing: a timer that has come due and been handed to this
// caller for the length of a lease.
type Due[K comparable] struct {
	// RunAt is the instant this firing is for, read back from the row.
	//
	// It is not decoration. Complete and Release match on it as well as on the
	// key, so a timer rescheduled while it was being fired is not marked fired
	// against a schedule it no longer has. Pass the Due value back rather than
	// its key, and that fence applies without anybody having to think about it.
	// (On MySQL and SQLite LeasedBy carries this fence as well as its own: every
	// write that moves a timer's instant takes the claim's name with it.)
	RunAt time.Time

	// LeasedBy names this claim, and Complete and Release match on it too.
	//
	// It is the second of the two fences, and it answers the race the instant
	// cannot see. A claim does not move run_at, so when a lease lapses on a
	// worker that is merely slow and a second worker takes the same firing, the
	// two are identical by key and by instant. The name is what tells them
	// apart: a straggler's Complete matches nothing rather than retiring a
	// firing the second worker is still running — which would then exclude that
	// worker's own Release as already-fired, and leave the timer recorded fired
	// having never succeeded.
	LeasedBy string

	// Key names the timer, decoded back through the set's codec.
	Key K

	// Payload is what was scheduled with the timer, unchanged. Nil if none was.
	Payload []byte

	// Late is how far past RunAt the claim happened, measured on the database's
	// clock. It is the number that says whether the fleet is keeping up.
	//
	// It is never negative: a timer is not claimable before its instant.
	Late time.Duration

	// Attempts counts claims of this timer, including this one. It is 1 on a
	// first claim, so a handler can tell a fresh firing from a retried one.
	Attempts int

	// Reclaimed reports that this claim took over a lease that lapsed rather
	// than one that was released or completed.
	//
	// It is the only visible trace of the package's failure-recovery mechanism.
	// A steady trickle is healthy — workers do die. A rate that tracks the claim
	// rate means leases are shorter than the work, and every timer is firing at
	// least twice.
	Reclaimed bool
}

// Stats is the set's shape, read in one round trip.
type Stats struct {
	// OldestDueLateness is how far past its instant the oldest claimable timer
	// already is, measured on the database's clock. Zero when nothing is
	// claimable.
	//
	// This is the number to alert on. Every other field is a level, and no level
	// distinguishes a set that is large because a lot is scheduled from one that
	// is large because nothing is firing.
	OldestDueLateness time.Duration
	// Outstanding counts timers that have not fired, whether or not their
	// instant has arrived.
	Outstanding int64
	// Due counts timers a Claim would hand out right now.
	Due int64
	// Leased counts timers currently being fired.
	Leased int64
	// Stalled counts unfired timers that have exhausted Config.MaxAttempts and
	// will never be claimed again. Always zero when MaxAttempts is unlimited.
	Stalled int64
	// Fired counts finished timers still inside the retention window.
	Fired int64
}

// Timers is a durable one-shot scheduler over one table: run this once at
// instant T, exactly once across the fleet, surviving restarts.
//
// It is safe for concurrent use, and is meant to be shared: one Timers per
// process per logical set, handed to every goroutine that schedules or fires.
//
// It owns no goroutine and needs no Close. The loop that fires timers is the
// caller's — Worker is the one this package supplies.
type Timers[K comparable] struct {
	clock  clock.Clock
	client database.Client
	codec  KeyCodec[K]
	o11y   observability.Observer

	// q is the querier sqlc-gen-unison generated from timers/internal/queries'
	// Postgres corpus, and split the one it generated from the corpus MySQL and
	// SQLite share. Exactly one is set, by New, from the client's dialect;
	// split being nil is what "this is Postgres" means everywhere below.
	// Nothing in this package composes SQL; see the package comment.
	q     timersdb.Querier
	split timerssplitdb.Querier

	scheduledCounter metrics.Int64Counter
	claimedCounter   metrics.Int64Counter
	reclaimedCounter metrics.Int64Counter
	firedCounter     metrics.Int64Counter
	releasedCounter  metrics.Int64Counter
	fencedCounter    metrics.Int64Counter
	cancelledCounter metrics.Int64Counter
	reapedCounter    metrics.Int64Counter
	retryCounter     metrics.Int64Counter

	// retrier re-runs a write that Postgres asked to have re-run. See
	// internal/pgretry for why these retries exist in a table this package
	// otherwise locks in a fixed order.
	retrier pgretry.Retrier

	outstandingGauge metrics.Int64Gauge
	dueGauge         metrics.Int64Gauge
	stalledGauge     metrics.Int64Gauge
	oldestDueGauge   metrics.Int64Gauge

	claimBatchHist   metrics.Float64Histogram
	claimLatencyHist metrics.Float64Histogram
	latenessHist     metrics.Float64Histogram

	// attrs labels every measurement with the set name. One process commonly
	// runs several sets against one table, and without this their counters
	// collapse into a single number in which a set that has stopped firing is
	// invisible beside the ones that are fine.
	attrs metric.MeasurementOption

	// wakeup is nil unless WithWakeup supplied one. A nil channel blocks forever
	// in a select, so Wait needs no branch for its absence.
	wakeup <-chan struct{}

	cfg Config
}

// New builds a timer set over client, which must be the database holding the
// timer table. Postgres, MySQL and SQLite are all served; see the package doc
// for what differs between them, which is the number of round trips a claim
// takes, SQLite's millisecond, and nothing a caller can otherwise observe.
//
// ctx is used to validate the config and is not retained; every method takes its
// own.
func New[K comparable](
	ctx context.Context,
	cfg *Config,
	client database.Client,
	opts ...Option,
) (*Timers[K], error) {
	if cfg == nil {
		return nil, ErrNilConfig
	}
	if client == nil {
		return nil, ErrNilDatabaseClient
	}

	d := client.Dialect()
	if !d.Valid() {
		return nil, platformerrors.Wrapf(dialect.ErrUnsupported, "timers dialect %q", d)
	}

	cfg.EnsureDefaults()

	if cfg.Name == "" {
		return nil, ErrEmptySetName
	}

	if err := cfg.ValidateWithContext(ctx); err != nil {
		return nil, platformerrors.Wrap(err, "validating timers config")
	}

	if !dialect.ValidIdentifier(cfg.resolvedTable()) {
		return nil, platformerrors.Wrapf(dialect.ErrInvalidIdentifier, "timer table %q", cfg.resolvedTable())
	}

	if cfg.NotifyChannel != "" {
		if !d.SupportsNotify() {
			return nil, platformerrors.Wrapf(ErrNotifyUnsupported, "timers dialect %q", d)
		}

		// The channel is bound as text by the statement this package emits, but
		// the listener on the other end has to render it into a LISTEN, which
		// takes no parameters. Vetting it here is what keeps that end from
		// having to.
		if !dialect.ValidIdentifier(cfg.NotifyChannel) {
			return nil, platformerrors.Wrapf(dialect.ErrInvalidIdentifier, "timer notify channel %q", cfg.NotifyChannel)
		}
	}

	o := newTimerOptions(opts)

	t := &Timers[K]{
		cfg:    *cfg,
		client: client,
		clock:  clock.NewClock(),
		codec:  DefaultKeyCodec[K](),
		wakeup: o.wakeup,
		attrs:  metric.WithAttributes(attribute.String(setNameKey, cfg.Name)),
	}

	if o.clock != nil {
		t.clock = o.clock
	}

	// The generated querier, instantiated once the prefix is settled: one of
	// two, because the dialects are served by two statement sets. See
	// timers/internal/queries.
	if err := t.buildQuerier(d, ddl.Qualify(cfg.TablePrefix)); err != nil {
		return nil, err
	}

	// Asserted rather than assumed: Option cannot name K, so this is where a
	// codec built for another key type is caught. Failing here means it is
	// caught at construction, before a single key has been written to the table
	// under a rendering nothing will ever decode.
	if o.keyCodec != nil {
		codec, ok := o.keyCodec.(KeyCodec[K])
		if !ok {
			return nil, platformerrors.Wrapf(ErrKeyCodecTypeMismatch,
				"codec is %T, want KeyCodec[%T]", o.keyCodec, *new(K))
		}

		t.codec = codec
	}

	// Every operation this set performs is about this one set, so the name is
	// stated once here instead of at each Begin below.
	t.o11y = observability.NewObserverWithValues(serviceName, o.logger, o.tracerProvider,
		map[string]any{setNameKey: cfg.Name})

	if err := t.buildInstruments(o.metricsProvider); err != nil {
		return nil, err
	}

	t.retrier = pgretry.Retrier{
		Logger:     t.o11y.Logger(),
		Counter:    t.retryCounter,
		AddOptions: []metric.AddOption{t.attrs},
		AttemptKey: attemptKey,
		Subject:    "timer",
		Attempts:   t.cfg.WriteAttempts,
	}

	return t, nil
}

// buildQuerier instantiates the generated querier the dialect is served by.
//
// The set is closed on both sides — New has already refused anything Valid
// declines — so the default arm is reachable only when this module learns a
// dialect neither generated package was generated for, which is a construction
// failure naming the dialect rather than a panic.
func (t *Timers[K]) buildQuerier(d dialect.Dialect, prefix string) error {
	var err error

	switch d {
	case dialect.Postgres:
		t.q, err = timersdb.New(timersdb.DialectPostgreSQL, prefix)
	case dialect.MySQL:
		t.split, err = timerssplitdb.New(timerssplitdb.DialectMySQL, prefix)
	case dialect.SQLite:
		t.split, err = timerssplitdb.New(timerssplitdb.DialectSQLite, prefix)
	default:
		err = platformerrors.Wrapf(dialect.ErrUnsupported, "no generated timers queries for dialect %q", d)
	}

	if err != nil {
		return platformerrors.Wrap(err, "building the timers querier")
	}

	return nil
}

// buildInstruments creates every metric the set records. Split out of New
// because it is a wall of near-identical error handling that says nothing about
// how a Timers is assembled.
func (t *Timers[K]) buildInstruments(metricsProvider metrics.Provider) error {
	mp := metrics.EnsureMetricsProvider(metricsProvider)

	counters := []struct {
		into *metrics.Int64Counter
		name string
	}{
		{&t.scheduledCounter, "timers_scheduled"},
		{&t.claimedCounter, "timers_claimed"},
		{&t.reclaimedCounter, "leases_expired"},
		{&t.firedCounter, "timers_fired"},
		{&t.releasedCounter, "timers_released"},
		{&t.fencedCounter, "timers_fenced"},
		{&t.cancelledCounter, "timers_cancelled"},
		{&t.reapedCounter, "timers_reaped"},
		{&t.retryCounter, "write_retries"},
	}
	for _, c := range counters {
		instrument, err := mp.NewInt64Counter(fmt.Sprintf("%s_%s", serviceName, c.name))
		if err != nil {
			return platformerrors.Wrapf(err, "creating %s counter", c.name)
		}

		*c.into = instrument
	}

	gauges := []struct {
		into *metrics.Int64Gauge
		name string
	}{
		{&t.outstandingGauge, "outstanding"},
		{&t.dueGauge, "due"},
		{&t.stalledGauge, "stalled"},
		{&t.oldestDueGauge, "oldest_due_lateness_seconds"},
	}
	for _, g := range gauges {
		instrument, err := mp.NewInt64Gauge(fmt.Sprintf("%s_%s", serviceName, g.name))
		if err != nil {
			return platformerrors.Wrapf(err, "creating %s gauge", g.name)
		}

		*g.into = instrument
	}

	histograms := []struct {
		into *metrics.Float64Histogram
		name string
	}{
		{&t.claimBatchHist, "claimed_batch_size"},
		{&t.claimLatencyHist, "claim_latency_ms"},
		{&t.latenessHist, "firing_lateness_ms"},
	}
	for _, h := range histograms {
		instrument, err := mp.NewFloat64Histogram(fmt.Sprintf("%s_%s", serviceName, h.name))
		if err != nil {
			return platformerrors.Wrapf(err, "creating %s histogram", h.name)
		}

		*h.into = instrument
	}

	return nil
}

// Name reports the logical timer set this Timers reads and writes.
func (t *Timers[K]) Name() string {
	return t.cfg.Name
}

// Clock reports the clock this set reads, for a caller assembling the instants
// it schedules against — the one this set was given, so a synctest bubble does
// not have to be threaded to two places.
func (t *Timers[K]) Clock() clock.Clock {
	return t.clock
}

// NextDue reports how long until the nearest outstanding timer becomes
// claimable, and whether there is one at all.
//
// It is the read that makes a timer poller cheap. A work queue polls because it
// cannot know when work will be enqueued; a timer set knows exactly when its
// next firing is owed, so it can sleep until then and issue no queries at all in
// between. That is the difference between a poll interval tuned as a compromise
// between latency and load, and one that is purely a backstop.
//
// The duration is non-positive when something is claimable now. The instant it
// measures to is when the row next becomes claimable rather than when it was
// meant to run, so a timer whose holder has died is counted at its lease expiry
// rather than at its long-past instant.
//
// It reads the writer, not a replica: a poller acting on replication-lagged
// scheduling data would sleep through timers that are already durable.
func (t *Timers[K]) NextDue(ctx context.Context) (time.Duration, bool, error) {
	ctx, op := t.o11y.Begin(ctx)
	defer op.End()

	row, err := t.readNextDue(ctx)
	if err != nil {
		return 0, false, op.Error(err, "reading the next due timer")
	}

	if row.Outstanding == 0 {
		return 0, false, nil
	}

	next := time.Duration(row.NextDueMicroseconds) * time.Microsecond

	op.SetValues(map[string]any{outstandingKey: row.Outstanding, nextDueKey: next.String()})

	return next, true, nil
}

// Wait paces a firing loop: it blocks until the next timer is due, until poll
// elapses, until a wakeup arrives, or until ctx is done, whichever comes first.
//
// It is the one piece of the loop this package supplies to callers writing their
// own, and it exists because the loop is otherwise theirs:
//
//	for {
//		due, err := set.Claim(ctx, 20, time.Minute)
//		// ...
//		if len(due) == 0 {
//			if err = set.Wait(ctx, time.Minute); err != nil {
//				return err
//			}
//		}
//	}
//
// Call it only when the last claim came back empty. Wait's floor exists to stop
// a spin, and applying it between full batches would pace a drain at one batch
// per floor instead of as fast as the handlers run.
//
// poll must be positive. It is the backstop that makes both the next-due read
// and the wakeup safe to lose, and losing wakes is normal: the signal is
// at-most-once, and a listener that reconnects misses whatever arrived while it
// was away. A loop with no backstop would sleep through every timer scheduled
// during a reconnect.
//
// Config.MinWakeInterval floors the sleep. It bounds a burst of wakes to one
// extra pass apiece, and — the case a timer set has and a work queue does not —
// it bounds the spin when the next-due read says something is claimable but the
// claim does not get it, because a fleet-mate took it first or because it has
// stalled out of attempts.
//
// Call it from one loop per Timers. A wake goes to a single receiver, so several
// loops sharing one would divide the wakes between them arbitrarily.
//
// Wait is not traced. A span per sleep would be a root span per idle tick, which
// is the same noise Claim declines to emit when it leases nothing. The next-due
// read inside it is.
func (t *Timers[K]) Wait(ctx context.Context, poll time.Duration) error {
	if poll <= 0 {
		return ErrInvalidPollInterval
	}

	return t.sleep(ctx, t.sleepFor(ctx, poll))
}

// sleepFor decides how long Wait parks: until the next timer is owed, but never
// longer than the poll backstop and never shorter than the wake floor.
func (t *Timers[K]) sleepFor(ctx context.Context, poll time.Duration) time.Duration {
	sleep := poll

	// A failed read is not fatal: the poll interval is exactly the fallback the
	// backstop exists to be, and a set that cannot be read right now is a set
	// whose Claim is about to report the same thing with a caller to tell.
	next, found, err := t.NextDue(ctx)
	if err != nil {
		t.o11y.Logger().Error("reading the next due timer, sleeping for the poll interval instead", err)
	} else if found {
		sleep = min(sleep, next)
	}

	return max(sleep, t.cfg.MinWakeInterval.Duration())
}

// sleep parks for d, returning early on a wakeup or a cancelled context.
func (t *Timers[K]) sleep(ctx context.Context, d time.Duration) error {
	// A Ticker rather than clock.Sleep, which blocks and so could not be raced
	// against the wakeup without a goroutine per pass. Only the first tick is
	// ever read.
	ticker := t.clock.NewTicker(d)
	defer ticker.Stop()

	select {
	case <-ctx.Done():
		return platformerrors.Wrap(ctx.Err(), "waiting for the next timer")
	case <-ticker.Chan():
		return nil
	case <-t.wakeup:
		return nil
	}
}

// Claim leases up to limit of the set's due timers for the given lease duration,
// atomically: nothing is selected without also being leased, so two claimants
// can never see the same firing. On Postgres that is one statement; on MySQL
// and SQLite it is three in one transaction — see the package doc.
//
// Due means unfired, unleased, past its instant, and — when Config.MaxAttempts
// is set, which it is by default — not yet out of attempts. The oldest debt goes
// first; there is no priority, because a timer already said what it wanted by
// naming an instant.
//
// The limit counts timers actually leased, so a full batch comes back whenever
// that many are due — a row another claimant holds is skipped and replaced, not
// subtracted. A short batch therefore means the set is nearly drained, and an
// empty one means nothing is due.
//
// The lease is what the caller promises to finish inside. There is no heartbeat
// and no way to extend one — a lease that lapses mid-firing hands the timer to
// somebody else, and the original worker's eventual Complete lands on a firing
// that is already done. That is a duplicate firing, not a lost one, which is why
// a handler has to be idempotent; if firing twice is not the same as firing
// once, this package is the wrong tool.
func (t *Timers[K]) Claim(ctx context.Context, limit int, lease time.Duration) ([]Due[K], error) {
	ctx, op := t.o11y.Begin(ctx, observability.WithValues(map[string]any{
		claimLimitKey: limit,
		leaseKey:      lease.String(),
	}))
	defer op.End()

	if lease <= 0 {
		return nil, op.Error(ErrInvalidLease, "claiming due timers")
	}

	if limit <= 0 || limit > t.cfg.MaxClaimBatch {
		limit = t.cfg.MaxClaimBatch
	}

	// Through the injected clock, not time.Now: this package hands one to the
	// ticker its Run loop paces on, and a histogram that read the wall clock
	// anyway was the one measurement a test driving that loop could not control.
	// Not op.Time, because the record below is deliberately on the success path
	// only — a claim that failed took no time worth a latency reading.
	startTime := t.clock.Now()

	due, err := t.claim(ctx, limit, lease)
	if err != nil {
		return nil, op.Error(err, "claiming due timers")
	}

	t.claimLatencyHist.Record(ctx, float64(t.clock.Since(startTime).Microseconds())/microsPerMilli, t.attrs)

	if len(due) == 0 {
		return nil, nil
	}

	var reclaimed int64
	for i := range due {
		if due[i].Reclaimed {
			reclaimed++
		}

		t.latenessHist.Record(ctx, float64(due[i].Late.Microseconds())/microsPerMilli, t.attrs)
	}

	t.claimedCounter.Add(ctx, int64(len(due)), t.attrs)
	t.claimBatchHist.Record(ctx, float64(len(due)), t.attrs)

	if reclaimed > 0 {
		t.reclaimedCounter.Add(ctx, reclaimed, t.attrs)
	}

	op.SetValues(map[string]any{claimedKey: len(due), reclaimedKey: reclaimed})

	return due, nil
}

// claim runs the statement and decodes the result. Separated from Claim so that
// the retry wrapper has a single unit to re-run: a partially scanned result set
// from a deadlocked statement must be discarded, not merged with the retry's.
func (t *Timers[K]) claim(ctx context.Context, limit int, lease time.Duration) ([]Due[K], error) {
	var due []Due[K]

	err := t.retrier.Do(ctx, "claim", func() error {
		var claimErr error

		due, claimErr = t.claimOnce(ctx, limit, lease)

		return claimErr
	})

	return due, err
}

// claimOnce is one attempt of claim.
func (t *Timers[K]) claimOnce(ctx context.Context, limit int, lease time.Duration) ([]Due[K], error) {
	// The name is minted here rather than in claim, so a retried attempt is a
	// new claim with a name of its own: an attempt that deadlocked may still
	// have leased rows, and reusing its name would let the retry report on them.
	leasedBy := identifiers.New()

	if t.split != nil {
		return t.claimSplit(ctx, limit, lease, leasedBy)
	}

	// The writer, not the reader: this is an UPDATE that happens to return rows,
	// and a read replica would both fail it and lose every lease it handed out.
	rows, err := t.q.ClaimDueTimers(ctx, t.client.Writer(), timersdb.ClaimDueTimersParams{
		TimerSet:          t.cfg.Name,
		AttemptCeiling:    int64(t.cfg.attemptCeiling()),
		ClaimLimit:        int64(limit),
		LeaseMicroseconds: lease.Microseconds(),
		LeasedBy:          &leasedBy,
	})
	if err != nil {
		return nil, platformerrors.Wrap(err, "leasing due timers")
	}

	due := make([]Due[K], 0, len(rows))

	for i := range rows {
		fired, decodeErr := t.claimedDue(&claimedRow{
			key:       rows[i].TimerKey,
			payload:   rows[i].Payload,
			runAt:     rows[i].RunAt,
			late:      rows[i].LateMicroseconds,
			attempts:  rows[i].Attempts,
			reclaimed: rows[i].Reclaimed,
		}, leasedBy)
		if decodeErr != nil {
			return nil, decodeErr
		}

		due = append(due, fired)
	}

	return due, nil
}

// claimedRow is one claimed row as either corpus returns it, reduced to what a
// Due is assembled from.
type claimedRow struct {
	runAt     time.Time
	key       string
	payload   []byte
	late      int64
	attempts  int64
	reclaimed bool
}

// claimedDue assembles one claimed row into the Due a caller is handed.
//
// A key that will not decode is the one failure here a caller cannot act on and
// must not be hidden: it means the table holds rows written under a different
// key type or codec, and every claim will keep leasing them. Failing the whole
// batch is the loud version of that, and the lease lapses on its own.
func (t *Timers[K]) claimedDue(row *claimedRow, leasedBy string) (Due[K], error) {
	key, err := t.codec.DecodeKey(row.key)
	if err != nil {
		return Due[K]{}, platformerrors.Wrapf(err, "decoding claimed timer key %q", row.key)
	}

	return Due[K]{
		RunAt:     row.runAt,
		LeasedBy:  leasedBy,
		Key:       key,
		Payload:   row.payload,
		Late:      max(time.Duration(row.late)*time.Microsecond, 0),
		Attempts:  int(row.attempts),
		Reclaimed: row.reclaimed,
	}, nil
}

// Complete retires firings that have been handled: the lease is dropped and the
// timer stops being claimable, forever. Rows are marked rather than deleted so
// that "did the expiry run, and when" stays answerable; Reap removes them once
// they age past Config.Retention.
//
// It takes the Due values Claim handed out rather than bare keys, because a
// firing is identified by its key, its instant and the claim holding it. A timer
// rescheduled while it was being fired no longer matches on the instant, and one
// whose lease was taken over no longer matches on the claim; either way this
// marks nothing and the row belongs to whoever holds it now. Cancelled and
// already-fired timers are ignored for the same reason: a straggler has nothing
// useful to do with an error.
//
// The reclaim is the case the instant alone cannot see, and the one that costs
// something. A claim does not move run_at, so a slow worker's completion would
// otherwise retire a firing a second worker is still running — and the second
// worker's own Release would then be excluded as already-fired, leaving the
// timer recorded fired having never succeeded.
//
// A lapsed lease nobody else took is still this claim's, and its completion
// still lands: the fence asks who holds the firing, not whether the lease is
// fresh. That is deliberate, and Worker.pass depends on it — it completes on a
// detached context precisely so an overrun still records what it did.
//
// Completing is idempotent, and scheduling a completed key again restarts it.
func (t *Timers[K]) Complete(ctx context.Context, fired ...Due[K]) error {
	ctx, op := t.o11y.Begin(ctx, observability.WithValue(timerCountKey, len(fired)))
	defer op.End()

	affected, err := t.writeFirings(ctx, "complete", fired,
		func(keys []string, instants []time.Time, holders []string) (int64, error) {
			return t.q.CompleteTimers(ctx, t.client.Writer(), timersdb.CompleteTimersParams{
				TimerSet:  t.cfg.Name,
				TimerKeys: keys,
				RunAts:    instants,
				LeasedBys: holders,
			})
		},
		func(holder string, keys []string) (int64, error) {
			return t.split.CompleteTimers(ctx, t.client.Writer(), timerssplitdb.CompleteTimersParams{
				TimerSet:  t.cfg.Name,
				LeasedBy:  &holder,
				TimerKeys: keys,
			})
		})
	if err != nil {
		return op.Error(err, "completing fired timers")
	}

	t.firedCounter.Add(ctx, affected, t.attrs)
	t.reportFenced(ctx, op, "complete", len(fired), affected)

	return nil
}

// reportFenced records the firings a write did not match.
//
// Not an error, and not returned as one: both writes report on a handler that
// has already run, and a timer the set never held, one that was cancelled, one
// whose schedule moved and one a second worker now holds are the same answer to
// the caller — there is nothing else to do. What separates them is a rate. A
// fleet whose leases are shorter than its handlers fires every timer twice and
// shows up here, and these are the only statements that can see it.
func (t *Timers[K]) reportFenced(
	ctx context.Context,
	op observability.Operation,
	label string,
	asked int,
	affected int64,
) {
	fenced := int64(asked) - affected
	if fenced <= 0 {
		return
	}

	t.fencedCounter.Add(ctx, fenced, t.attrs)
	op.SpanOnly(fencedKey, fenced)
	t.o11y.Logger().WithValues(map[string]any{
		timerCountKey: asked,
		fencedKey:     fenced,
	}).Info("timers " + label + " matched fewer firings than it named; their leases are somebody else's now")
}

// Release hands firings back before their leases lapse, pushing each one out by
// delay and recording cause as its last error.
//
// A zero delay and a nil cause is the plain hand-back — "I am not going to get
// to this" — and needs no ceremony. A non-zero delay is how a caller backs off a
// failing timer without a scheduler of its own; retry/config's DelayFor computes
// the same schedule the rest of this module retries on.
//
// Releasing is optional. An unreleased lease lapses and the timer returns
// anyway, just later, which is why nothing here treats a failed Release as
// fatal. What it buys is the delay and the recorded reason: without it, a failing
// timer comes straight back and spins against whatever it failed on until it
// exhausts Config.MaxAttempts.
//
// The delay moves the timer's instant rather than holding it behind a separate
// column, so a released timer is genuinely rescheduled — and, as with Complete,
// a release whose instant no longer matches the row does nothing, so a
// reschedule that landed in the meantime is not dragged backwards. The claim
// fences it the same way and for Complete's reason read backwards: a straggler's
// hand-back would drop a lease a second worker is holding, push that worker's
// timer out from under it, and overwrite its record of why with a cause from an
// attempt nobody is waiting on.
func (t *Timers[K]) Release(ctx context.Context, delay time.Duration, cause error, fired ...Due[K]) error {
	ctx, op := t.o11y.Begin(ctx, observability.WithValue(timerCountKey, len(fired)))
	defer op.End()

	delay = max(delay, 0)

	lastError := truncatedCause(cause)

	affected, err := t.writeFirings(ctx, "release", fired,
		func(keys []string, instants []time.Time, holders []string) (int64, error) {
			return t.q.ReleaseTimers(ctx, t.client.Writer(), timersdb.ReleaseTimersParams{
				TimerSet:          t.cfg.Name,
				DelayMicroseconds: delay.Microseconds(),
				LastError:         lastError,
				TimerKeys:         keys,
				RunAts:            instants,
				LeasedBys:         holders,
			})
		},
		func(holder string, keys []string) (int64, error) {
			return t.split.ReleaseTimers(ctx, t.client.Writer(), timerssplitdb.ReleaseTimersParams{
				DelayMicroseconds: delay.Microseconds(),
				LastError:         lastError,
				TimerSet:          t.cfg.Name,
				LeasedBy:          &holder,
				TimerKeys:         keys,
			})
		})
	if err != nil {
		return op.Error(err, "releasing timers")
	}

	t.releasedCounter.Add(ctx, affected, t.attrs)
	t.reportFenced(ctx, op, "release", len(fired), affected)

	return nil
}

// Cancel removes timers outright, whatever their schedule and whether or not
// they have already fired, and reports how many rows it deleted.
//
// The count is the answer to the question a cancel actually asks. "Stop the
// trial-expiry email" is only satisfied if the row was still there to delete: a
// zero means the timer had already fired, or had already been cancelled, or was
// never scheduled — and the caller usually has to do something different in the
// first of those cases. Cancelling a timer somebody currently holds a lease on
// is allowed and reports one, but their firing is already in flight; the cancel
// stops the row coming back, not the handler that is running.
//
// It deletes rather than marking. A cancelled timer has no history worth
// keeping, and keeping it would mean Schedule had to distinguish "reschedule a
// cancelled timer" from "reschedule a fired one".
//
// It writes on the caller's transaction, for the reason Schedule does: a
// subject's deletion and the cancel of the timer that fires about it are one
// fact, so cancelling in the transaction that deletes the subject leaves no
// timer firing for a subject that is gone, and no subject left standing with its
// timer cancelled. As with Schedule, a deadlock comes back as an error for the
// transaction's owner to re-run — database.RetryOnConflict is the way — and the
// count is what the statement deleted inside that transaction, which is what
// the commit makes true.
func (t *Timers[K]) Cancel(ctx context.Context, tx database.Tx, keys ...K) (int64, error) {
	ctx, op := t.o11y.Begin(ctx, observability.WithValue(timerCountKey, len(keys)))
	defer op.End()

	if tx == nil {
		return 0, op.Error(ErrNilTransaction, "cancelling timers")
	}

	if len(keys) == 0 {
		return 0, nil
	}

	encoded := make([]string, 0, len(keys))

	for i := range keys {
		one, err := encodeKey(t.codec, keys[i])
		if err != nil {
			return 0, op.Error(err, "encoding timer key")
		}

		encoded = append(encoded, one)
	}

	encoded = sortAndDedupe(encoded)

	var (
		affected int64
		err      error
	)

	if t.split != nil {
		affected, err = t.split.CancelTimers(ctx, tx, timerssplitdb.CancelTimersParams{
			TimerSet:  t.cfg.Name,
			TimerKeys: encoded,
		})
	} else {
		affected, err = t.q.CancelTimers(ctx, tx, timersdb.CancelTimersParams{
			TimerSet:  t.cfg.Name,
			TimerKeys: encoded,
		})
	}

	if err != nil {
		return 0, op.Error(err, "cancelling timers")
	}

	op.Set(cancelledKey, affected)

	t.cancelledCounter.Add(ctx, affected, t.attrs)

	return affected, nil
}

// Reap deletes fired timers that have aged past Config.Retention, up to
// Config.ReapBatchSize of them, and reports how many it removed.
//
// It is a method rather than a loop this package runs, because a consumer
// already has a scheduler — see the jobs package — and a component that starts
// its own timers is a component that has to be told when to stop. Call it on a
// period comfortably shorter than the time it takes ReapBatchSize firings to
// accumulate; a return value equal to the batch size means retention is falling
// behind and the period is too long.
func (t *Timers[K]) Reap(ctx context.Context) (int64, error) {
	ctx, op := t.o11y.Begin(ctx)
	defer op.End()

	var affected int64

	err := t.retrier.Do(ctx, "reap", func() error {
		var execErr error

		if t.split != nil {
			affected, execErr = t.reapSplit(ctx)

			return execErr
		}

		affected, execErr = t.q.ReapFiredTimers(ctx, t.client.Writer(), timersdb.ReapFiredTimersParams{
			TimerSet:              t.cfg.Name,
			RetentionMicroseconds: t.cfg.Retention.Duration().Microseconds(),
			ReapLimit:             int64(t.cfg.ReapBatchSize),
		})
		if execErr != nil {
			return platformerrors.Wrap(execErr, "reaping fired timers")
		}

		return nil
	})
	if err != nil {
		return 0, op.Error(err, "reaping fired timers")
	}

	op.Set(reapedKey, affected)

	if affected > 0 {
		t.reapedCounter.Add(ctx, affected, t.attrs)
	}

	return affected, nil
}

// Stats reads the set's shape and records it to the gauges.
//
// It is the health signal: nothing in this package fails loudly, so a set whose
// fleet has stopped firing looks exactly like an idle one until somebody counts
// what is overdue. Sample it on a timer rather than per claim — every field is
// an aggregate over the set, and at claim cadence the read costs more than the
// firing it reports on.
func (t *Timers[K]) Stats(ctx context.Context) (Stats, error) {
	ctx, op := t.o11y.Begin(ctx)
	defer op.End()

	row, err := t.readStats(ctx)
	if err != nil {
		return Stats{}, op.Error(err, "reading timer stats")
	}

	stats := Stats{
		Outstanding: row.Outstanding,
		Due:         row.Due,
		Leased:      row.Leased,
		Stalled:     row.Stalled,
		Fired:       row.Fired,
	}

	if row.OldestDueMicroseconds > 0 {
		stats.OldestDueLateness = time.Duration(row.OldestDueMicroseconds) * time.Microsecond
	}

	lateSeconds := int64(stats.OldestDueLateness.Seconds())

	t.outstandingGauge.Record(ctx, stats.Outstanding, t.attrs)
	t.dueGauge.Record(ctx, stats.Due, t.attrs)
	t.stalledGauge.Record(ctx, stats.Stalled, t.attrs)
	t.oldestDueGauge.Record(ctx, lateSeconds, t.attrs)

	op.SetValues(map[string]any{
		outstandingKey: stats.Outstanding,
		dueKey:         stats.Due,
		oldestDueKey:   lateSeconds,
	})

	return stats, nil
}

// nextDueRow is the sleep hint's row, which the two generated queriers declare
// field for field alike.
type nextDueRow timersdb.ReadNextDueTimerRow

// readNextDue runs the sleep hint against whichever corpus the set was built
// over. The writer, for the reason NextDue gives.
func (t *Timers[K]) readNextDue(ctx context.Context) (nextDueRow, error) {
	if t.split != nil {
		row, err := t.split.ReadNextDueTimer(ctx, t.client.Writer(), timerssplitdb.ReadNextDueTimerParams{
			TimerSet:       t.cfg.Name,
			AttemptCeiling: int64(t.cfg.attemptCeiling()),
		})

		return nextDueRow(row), err
	}

	row, err := t.q.ReadNextDueTimer(ctx, t.client.Writer(), timersdb.ReadNextDueTimerParams{
		TimerSet:       t.cfg.Name,
		AttemptCeiling: int64(t.cfg.attemptCeiling()),
	})

	return nextDueRow(row), err
}

// statsRow is the health read's row, which the two generated queriers declare
// field for field alike.
type statsRow timersdb.ReadTimerStatsRow

// readStats runs the health read against whichever corpus the set was built
// over.
func (t *Timers[K]) readStats(ctx context.Context) (statsRow, error) {
	if t.split != nil {
		row, err := t.split.ReadTimerStats(ctx, t.client.Reader(), timerssplitdb.ReadTimerStatsParams{
			TimerSet:       t.cfg.Name,
			AttemptCeiling: int64(t.cfg.attemptCeiling()),
		})

		return statsRow(row), err
	}

	row, err := t.q.ReadTimerStats(ctx, t.client.Reader(), timersdb.ReadTimerStatsParams{
		TimerSet:       t.cfg.Name,
		AttemptCeiling: int64(t.cfg.attemptCeiling()),
	})

	return statsRow(row), err
}

// firingRef is one firing reduced to what the statements bind: the encoded key,
// the instant that fences it, and the claim that holds it.
type firingRef struct {
	runAt    time.Time
	key      string
	leasedBy string
}

// writeFirings is the shape Complete and Release share: encode the firings,
// split them into the three arrays their Postgres statements bind, run the
// write with the retry wrapper, and report how many rows it touched.
//
// On MySQL and SQLite there are no arrays to keep parallel, and held is called
// instead, once per claim the batch names with that claim's keys — see
// byHolder. That is almost always once: a batch is what one Claim handed out.
// Each call is retried on its own, so a retry never re-runs a claim's write
// that already landed.
//
// The firings are sorted by key before they are split. That is the lock-ordering
// discipline, applied at the one place both writers pass through, so a third
// added later inherits it rather than having to remember it — and the split is
// what keeps the pairing positional: the nth key, the nth instant and the nth
// claim are one firing, which is the fact the statements' ORDINALITY join reads.
func (t *Timers[K]) writeFirings(
	ctx context.Context,
	label string,
	fired []Due[K],
	write func(keys []string, instants []time.Time, holders []string) (int64, error),
	held func(holder string, keys []string) (int64, error),
) (int64, error) {
	if len(fired) == 0 {
		return 0, nil
	}

	rows := make([]firingRef, 0, len(fired))

	for i := range fired {
		key, err := encodeKey(t.codec, fired[i].Key)
		if err != nil {
			return 0, err
		}

		rows = append(rows, firingRef{key: key, runAt: fired[i].RunAt, leasedBy: fired[i].LeasedBy})
	}

	rows = sortAndDedupeFirings(rows)

	if t.split != nil {
		return t.writeHeld(ctx, label, rows, held)
	}

	keys := make([]string, 0, len(rows))
	instants := make([]time.Time, 0, len(rows))
	holders := make([]string, 0, len(rows))

	for i := range rows {
		keys = append(keys, rows[i].key)
		instants = append(instants, rows[i].runAt)
		holders = append(holders, rows[i].leasedBy)
	}

	var affected int64

	err := t.retrier.Do(ctx, label, func() error {
		var execErr error

		affected, execErr = write(keys, instants, holders)

		return execErr
	})

	return affected, err
}

// writeHeld runs a claim writer's statement once per claim the batch names, and
// sums what they matched.
func (t *Timers[K]) writeHeld(
	ctx context.Context,
	label string,
	refs []firingRef,
	held func(holder string, keys []string) (int64, error),
) (int64, error) {
	holders, keys := byHolder(refs)

	var total int64

	for _, holder := range holders {
		var affected int64

		if err := t.retrier.Do(ctx, label, func() error {
			var execErr error

			affected, execErr = held(holder, keys[holder])

			return execErr
		}); err != nil {
			return total, err
		}

		total += affected
	}

	return total, nil
}

// truncatedCause renders a release's cause as the nullable text the statement
// binds. A plain hand-back has no error to record, and NULL is what "no error"
// means in that column — an empty string would be a recorded failure with
// nothing to say about itself.
//
// The bound is internal/pgretry's, not a second copy of it: what fits in a
// last_error column is the same fact for every table in this module that has
// one, and a pathological driver error bloating a row is the case it exists for.
func truncatedCause(cause error) *string {
	if cause == nil {
		return nil
	}

	truncated := platformerrors.TruncateError(cause, pgretry.MaxStoredErrLen)

	return &truncated
}
