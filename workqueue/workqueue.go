package workqueue

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/primandproper/platform-go/v16/workqueue/internal/workqueuedb"
	"github.com/primandproper/platform-go/v16/workqueue/internal/workqueuesplitdb"

	"github.com/primandproper/primitives-go/v3/batching"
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
const serviceName = "workqueue"

// Observability keys for this package's spans and log fields. Declared once so
// that a field set on a span and the same field logged alongside it cannot
// drift apart, and so the workqueue. prefix is applied uniformly — an
// un-namespaced attribute name collides with every other component writing to
// the same trace.
const (
	queueNameKey     = "workqueue.queue"
	itemCountKey     = "workqueue.item_count"
	claimedKey       = "workqueue.claimed"
	reclaimedKey     = "workqueue.reclaimed"
	fencedKey        = "workqueue.fenced"
	extendedKey      = "workqueue.extended"
	claimLimitKey    = "workqueue.claim_limit"
	leaseKey         = "workqueue.lease"
	attemptKey       = "workqueue.attempt"
	depthKey         = "workqueue.depth"
	readyKey         = "workqueue.ready"
	oldestReadyKey   = "workqueue.oldest_ready_age_seconds"
	requeuedKey      = "workqueue.requeued"
	reapedKey        = "workqueue.reaped"
	notifyChannelKey = "workqueue.notify_channel"
)

// microsPerMilli converts the microsecond-resolution latency this package
// measures into the milliseconds every other histogram in the module reports.
const microsPerMilli = 1000.0

// Item is one leased unit of work.
//
// It carries no timestamp, deliberately. The lease was just stamped from the
// server's now(), so a deadline expressed against the caller's clock would be
// exactly the process-clock dependency this package exists to remove; if a
// worker needs to know whether it still holds the lease, the answer is to finish
// and let Complete match nothing rather than to compare clocks.
//
// What it does carry is the claim's name, which is how Complete comes to match
// nothing. That is a fact rather than a hope: the name is compared in the
// statement, against a value only a later claim can have overwritten.
type Item[K comparable] struct {
	// Key names the work. It is the key that was enqueued, decoded back through
	// the queue's codec.
	Key K
	// LeasedBy names this claim, and it is what Complete, Release and Extend
	// address the item with alongside its key.
	//
	// It is not a timestamp, which is why it is here and a deadline is not: it
	// is an identity, and comparing it involves no clock at all. The item is
	// this claim's while the row still names it, and the moment another worker
	// takes over a lapsed lease the row names theirs instead — so a straggler's
	// Complete matches nothing rather than retiring work somebody else is in
	// the middle of. Pass the Item back rather than its key and that applies
	// without anybody having to think about it.
	LeasedBy string
	// Priority is the item's current priority, which may be higher than the one
	// it was first enqueued with — re-enqueueing raises it.
	Priority int
	// Attempts counts claims of this item, including this one. It is 1 on a
	// first claim, so a worker can tell a fresh item from a retried one.
	Attempts int
	// Reclaimed reports that this claim took over a lease that lapsed rather
	// than one that was released or completed.
	//
	// It is the only visible trace of the package's failure-recovery mechanism.
	// A steady trickle is healthy — workers do die. A rate that tracks the claim
	// rate means leases are shorter than the work, and every item is being done
	// at least twice.
	Reclaimed bool
}

// Stats is the queue's shape, read in one round trip.
type Stats struct {
	// OldestReadyAge is how long the oldest claimable item has been waiting,
	// measured on the database's clock. Zero when nothing is claimable.
	//
	// This is the number to alert on. Every other field is a level, and no level
	// distinguishes a queue that is deep because it is busy from one that is
	// deep because it has stopped.
	OldestReadyAge time.Duration
	// Pending counts items that have not been completed, whether or not they are
	// currently claimable.
	Pending int64
	// Ready counts items a Claim would hand out right now.
	Ready int64
	// Leased counts items currently held by a worker.
	Leased int64
	// Stalled counts pending items that have exhausted Config.MaxAttempts and
	// will never be claimed again. Always zero when MaxAttempts is unlimited.
	Stalled int64
	// Completed counts finished items still inside the retention window.
	Completed int64
}

// Queue is a leased work queue over one table.
//
// It is safe for concurrent use, and is meant to be shared: one Queue per
// process per logical queue, handed to every goroutine that enqueues or claims.
// Enqueue's group commit is what makes that sharing pay — a Queue per caller
// would merge nothing.
//
// A Queue owns a goroutine and must be Closed.
type Queue[K comparable] struct {
	// lastWake anchors the wake floor, guarded by wakeMu below because a Queue
	// is shared. It is the one place this package reads a process clock, and it
	// is allowed to: it paces this process's own polling, and no part of the
	// schedule depends on it — which is what the database's now() is for.
	lastWake time.Time
	client   database.Client
	codec    KeyCodec[K]
	o11y     observability.Observer

	// q is the querier sqlc-gen-unison generated from
	// workqueue/internal/queries' Postgres corpus, and split the one it
	// generated from the corpus MySQL and SQLite share. Exactly one is set, by
	// New, from the client's dialect; split being nil is what "this is
	// Postgres" means everywhere below. Nothing in this package composes SQL;
	// see the package comment.
	q     workqueuedb.Querier
	split workqueuesplitdb.Querier

	enqueuedCounter  metrics.Int64Counter
	claimedCounter   metrics.Int64Counter
	reclaimedCounter metrics.Int64Counter
	completedCounter metrics.Int64Counter
	extendedCounter  metrics.Int64Counter
	releasedCounter  metrics.Int64Counter
	fencedCounter    metrics.Int64Counter
	removedCounter   metrics.Int64Counter
	requeuedCounter  metrics.Int64Counter
	reapedCounter    metrics.Int64Counter
	retryCounter     metrics.Int64Counter

	// retrier re-runs a write that Postgres asked to have re-run. See
	// internal/pgretry for why these retries exist in a table this package
	// otherwise locks in a fixed order.
	retrier pgretry.Retrier

	depthGauge      metrics.Int64Gauge
	readyGauge      metrics.Int64Gauge
	stalledGauge    metrics.Int64Gauge
	oldestReadyeAge metrics.Int64Gauge

	claimBatchHist   metrics.Float64Histogram
	enqueueBatchHist metrics.Float64Histogram
	claimLatencyHist metrics.Float64Histogram

	// attrs labels every measurement with the queue name. One process commonly
	// runs several queues against one table, and without this their counters
	// collapse into a single number in which a queue that has stopped draining
	// is invisible beside the ones that are fine.
	attrs metric.MeasurementOption

	batcher *batching.GroupCommit[encodedEntry]

	// wakeup is nil unless WithWakeup supplied one. A nil channel blocks
	// forever in a select, so Wait needs no branch for its absence.
	wakeup <-chan struct{}

	cfg Config

	wakeMu sync.Mutex
}

// New builds a Queue over client, which must be the database holding the queue
// table. Postgres, MySQL and SQLite are all served; see the package doc for what
// differs between them, which is the number of round trips and nothing a caller
// can otherwise observe.
//
// ctx is used to validate the config and is not retained; every method takes its
// own.
func New[K comparable](
	ctx context.Context,
	cfg *Config,
	client database.Client,
	opts ...Option,
) (*Queue[K], error) {
	if cfg == nil {
		return nil, ErrNilConfig
	}
	if client == nil {
		return nil, ErrNilDatabaseClient
	}

	d := client.Dialect()
	if !d.Valid() {
		return nil, platformerrors.Wrapf(dialect.ErrUnsupported, "work queue dialect %q", d)
	}

	cfg.EnsureDefaults()

	if cfg.Name == "" {
		return nil, ErrEmptyQueueName
	}

	if err := cfg.ValidateWithContext(ctx); err != nil {
		return nil, platformerrors.Wrap(err, "validating work queue config")
	}

	if !dialect.ValidIdentifier(cfg.resolvedTable()) {
		return nil, platformerrors.Wrapf(dialect.ErrInvalidIdentifier, "work queue table %q", cfg.resolvedTable())
	}

	if cfg.NotifyChannel != "" {
		if !d.SupportsNotify() {
			return nil, platformerrors.Wrapf(ErrNotifyUnsupported, "work queue dialect %q", d)
		}

		// The channel is bound as text by the statement this package emits, but
		// the listener on the other end has to render it into a LISTEN, which
		// takes no parameters. Vetting it here is what keeps that end from
		// having to.
		if !dialect.ValidIdentifier(cfg.NotifyChannel) {
			return nil, platformerrors.Wrapf(dialect.ErrInvalidIdentifier, "work queue notify channel %q", cfg.NotifyChannel)
		}
	}

	q := &Queue[K]{
		cfg:    *cfg,
		client: client,
		codec:  DefaultKeyCodec[K](),
		attrs:  metric.WithAttributes(attribute.String(queueNameKey, cfg.Name)),
	}

	// The generated querier, instantiated once the prefix is settled: one of
	// two, because the dialects are served by two statement sets. See
	// workqueue/internal/queries.
	if err := q.buildQuerier(d, ddl.Qualify(cfg.TablePrefix)); err != nil {
		return nil, err
	}

	var (
		o   = newQueueOptions(opts)
		err error
	)

	q.wakeup = o.wakeup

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

		q.codec = codec
	}

	// Every operation this queue performs is about this one queue, so the name
	// is stated once here instead of at each Begin below.
	q.o11y = observability.NewObserverWithValues(serviceName, o.logger, o.tracerProvider,
		map[string]any{queueNameKey: cfg.Name})

	if err = q.buildInstruments(o.metricsProvider); err != nil {
		return nil, err
	}

	q.retrier = pgretry.Retrier{
		Logger:     q.o11y.Logger(),
		Counter:    q.retryCounter,
		AddOptions: []metric.AddOption{q.attrs},
		AttemptKey: attemptKey,
		Subject:    "work queue",
		Attempts:   q.cfg.WriteAttempts,
	}

	// The flush deliberately runs on a context of its own rather than any
	// caller's; see batching.GroupCommit for why a shared batch cannot inherit
	// one waiter's cancellation.
	if q.batcher, err = newEnqueueBatcher(q.upsert,
		batching.WithLogger(o.logger),
		batching.WithTracerProvider(o.tracerProvider),
		batching.WithMetricsProvider(o.metricsProvider),
	); err != nil {
		return nil, err
	}

	return q, nil
}

// buildQuerier instantiates the generated querier the dialect is served by.
//
// The set is closed on both sides — New has already refused anything Valid
// declines — so the default arm is reachable only when this module learns a
// dialect neither generated package was generated for, which is a construction
// failure naming the dialect rather than a panic.
func (q *Queue[K]) buildQuerier(d dialect.Dialect, prefix string) error {
	var err error

	switch d {
	case dialect.Postgres:
		q.q, err = workqueuedb.New(workqueuedb.DialectPostgreSQL, prefix)
	case dialect.MySQL:
		q.split, err = workqueuesplitdb.New(workqueuesplitdb.DialectMySQL, prefix)
	case dialect.SQLite:
		q.split, err = workqueuesplitdb.New(workqueuesplitdb.DialectSQLite, prefix)
	default:
		err = platformerrors.Wrapf(dialect.ErrUnsupported, "no generated work queue queries for dialect %q", d)
	}

	if err != nil {
		return platformerrors.Wrap(err, "building the work queue querier")
	}

	return nil
}

// buildInstruments creates every metric the queue records. Split out of New
// because it is a wall of near-identical error handling that says nothing about
// how a Queue is assembled.
func (q *Queue[K]) buildInstruments(metricsProvider metrics.Provider) error {
	mp := metrics.EnsureMetricsProvider(metricsProvider)

	counters := []struct {
		into *metrics.Int64Counter
		name string
	}{
		{&q.enqueuedCounter, "items_enqueued"},
		{&q.claimedCounter, "items_claimed"},
		{&q.reclaimedCounter, "leases_expired"},
		{&q.completedCounter, "items_completed"},
		{&q.extendedCounter, "leases_extended"},
		{&q.releasedCounter, "items_released"},
		{&q.fencedCounter, "items_fenced"},
		{&q.removedCounter, "items_removed"},
		{&q.requeuedCounter, "items_requeued"},
		{&q.reapedCounter, "items_reaped"},
		{&q.retryCounter, "write_retries"},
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
		{&q.depthGauge, "depth"},
		{&q.readyGauge, "ready_depth"},
		{&q.stalledGauge, "stalled_depth"},
		{&q.oldestReadyeAge, "oldest_ready_age_seconds"},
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
		{&q.claimBatchHist, "claimed_batch_size"},
		{&q.enqueueBatchHist, "enqueue_batch_size"},
		{&q.claimLatencyHist, "claim_latency_ms"},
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

// Name reports the logical queue this Queue reads and writes.
func (q *Queue[K]) Name() string {
	return q.cfg.Name
}

// Close stops the enqueue batcher, writing whatever it still holds so that a
// caller blocked in Enqueue during shutdown gets a real answer instead of
// hanging until its own context expires.
//
// Safe to call more than once. Enqueue after Close returns ErrClosed; every
// other method keeps working, because they hold no state of their own — a
// worker draining its last claimed batch does not need the batcher.
func (q *Queue[K]) Close(ctx context.Context) error {
	ctx, op := q.o11y.Begin(ctx)
	defer op.End()

	if err := q.batcher.Close(ctx); err != nil {
		return op.Error(err, "closing work queue")
	}

	return nil
}

// Wait paces a claim loop: it blocks until a wakeup arrives, until poll
// elapses, or until ctx is done, whichever comes first.
//
// It is the one piece of the loop this package supplies, and it exists because
// the loop is otherwise the caller's:
//
//	for {
//		items, err := queue.Claim(ctx, 10, time.Minute)
//		// ...
//		if len(items) == 0 {
//			if err = queue.Wait(ctx, time.Second); err != nil {
//				return err
//			}
//		}
//	}
//
// Without WithWakeup it is a sleep, and a loop written around it behaves
// exactly as one written around time.Sleep. With one, an enqueue that lands a
// millisecond after a poll is claimed a millisecond later instead of a poll
// interval later, and an idle worker stops issuing a claim per tick — which is
// the larger win, because idle is what a work queue mostly is.
//
// poll must be positive. It is the backstop that makes the wakeup safe to lose,
// and losing wakes is normal: the signal is at-most-once, and a listener that
// reconnects misses whatever arrived while it was away. A loop with no backstop
// would stop forever the first time that happened.
//
// Config.MinWakeInterval floors how often a wake can return, so a burst of
// enqueues costs one extra claim rather than one per enqueue. Wait holds the
// wake for the remainder of the interval rather than discarding it, so the last
// enqueue of a burst is still claimed promptly.
//
// Call it from one loop per Queue. A wake goes to a single receiver, so several
// loops sharing a Queue would divide the wakes between them arbitrarily and run
// on their poll intervals the rest of the time — correct, but pointless. Give
// each loop its own Queue and its own Listener.
//
// Wait is not traced. A span per poll would be a root span per idle tick, which
// is the same noise Claim declines to emit when it leases nothing.
func (q *Queue[K]) Wait(ctx context.Context, poll time.Duration) error {
	if poll <= 0 {
		return ErrInvalidPollInterval
	}

	timer := time.NewTimer(poll)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return platformerrors.Wrap(ctx.Err(), "waiting for work queue")
	case <-timer.C:
		return nil
	case <-q.wakeup:
		hold := q.reserveWake()
		if hold <= 0 {
			return nil
		}

		select {
		case <-ctx.Done():
			return platformerrors.Wrap(ctx.Err(), "waiting out the work queue wake floor")
		case <-time.After(hold):
			return nil
		}
	}
}

// reserveWake claims the next wake slot and reports how long the caller must
// hold before taking it.
//
// The reservation is what bounds a burst: the slot moves forward whether or not
// the caller had to wait, so a second waker arriving during the hold is pushed
// behind the first rather than joining it.
func (q *Queue[K]) reserveWake() time.Duration {
	q.wakeMu.Lock()
	defer q.wakeMu.Unlock()

	now := time.Now()

	if earliest := q.lastWake.Add(q.cfg.MinWakeInterval.Duration()); now.Before(earliest) {
		q.lastWake = earliest

		return earliest.Sub(now)
	}

	q.lastWake = now

	return 0
}

// Claim leases up to limit of the queue's due items for the given lease
// duration, atomically: nothing is selected without also being leased, so two
// claimers can never see the same item. On Postgres that is one statement; on
// MySQL and SQLite it is three in one transaction — see the package doc.
//
// Due means unfinished, unleased, past its delay, and — when Config.MaxAttempts
// is set — not yet out of attempts. Ties are broken by priority first and by
// waiting time second, so the loudest and then the oldest work goes first.
//
// The limit counts items actually leased, so a full batch comes back whenever
// that many items are due — a row another claimer holds is skipped and replaced,
// not subtracted. A short batch therefore means the queue is nearly drained, and
// an empty one means it is.
//
// The lease is what the caller promises to finish inside, or to push out with
// Extend before it lapses. Nothing does that on the caller's behalf — Runner is
// the loop that does — and a lease that lapses mid-work hands the item to
// somebody else, so both workers end up doing it. That is waste, provided the
// work is idempotent; if it is not, this package is the wrong tool.
//
// It is waste rather than corruption because the claim also stamps a name, and
// every Item this returns carries it. The original worker's eventual Complete
// addresses the item under a name the row no longer holds and retires nothing,
// so the duplicate stays a duplicate instead of becoming a lost item. See
// Item.LeasedBy.
func (q *Queue[K]) Claim(ctx context.Context, limit int, lease time.Duration) ([]Item[K], error) {
	ctx, op := q.o11y.Begin(ctx, observability.WithValues(map[string]any{
		claimLimitKey: limit,
		leaseKey:      lease.String(),
	}))
	defer op.End()

	if lease <= 0 {
		return nil, op.Error(ErrInvalidLease, "claiming work queue items")
	}

	if limit <= 0 || limit > q.cfg.MaxClaimBatch {
		limit = q.cfg.MaxClaimBatch
	}

	startTime := time.Now()

	items, err := q.claim(ctx, limit, lease)
	if err != nil {
		return nil, op.Error(err, "claiming work queue items")
	}

	q.claimLatencyHist.Record(ctx, float64(time.Since(startTime).Microseconds())/microsPerMilli, q.attrs)

	if len(items) == 0 {
		return nil, nil
	}

	var reclaimed int64
	for i := range items {
		if items[i].Reclaimed {
			reclaimed++
		}
	}

	q.claimedCounter.Add(ctx, int64(len(items)), q.attrs)
	q.claimBatchHist.Record(ctx, float64(len(items)), q.attrs)

	if reclaimed > 0 {
		q.reclaimedCounter.Add(ctx, reclaimed, q.attrs)
	}

	op.SetValues(map[string]any{claimedKey: len(items), reclaimedKey: reclaimed})

	return items, nil
}

// claim runs the statement and decodes the result. Separated from Claim so that
// the retry wrapper has a single unit to re-run: a partially scanned result set
// from a deadlocked statement must be discarded, not merged with the retry's.
func (q *Queue[K]) claim(ctx context.Context, limit int, lease time.Duration) ([]Item[K], error) {
	var items []Item[K]

	err := q.retrier.Do(ctx, "claim", func() error {
		var claimErr error

		items, claimErr = q.claimOnce(ctx, limit, lease)

		return claimErr
	})

	return items, err
}

// claimOnce is one attempt of claim.
func (q *Queue[K]) claimOnce(ctx context.Context, limit int, lease time.Duration) ([]Item[K], error) {
	// The name is minted here rather than in claim, so a retried attempt is a
	// new claim with a name of its own: an attempt that deadlocked may still
	// have leased rows, and reusing its name would let the retry report on them.
	leasedBy := identifiers.New()

	if q.split != nil {
		return q.claimSplit(ctx, limit, lease, leasedBy)
	}

	// The writer, not the reader: this is an UPDATE that happens to return rows,
	// and a read replica would both fail it and lose every lease it handed out.
	rows, err := q.q.ClaimDueItems(ctx, q.client.Writer(), workqueuedb.ClaimDueItemsParams{
		QueueName:         q.cfg.Name,
		AttemptCeiling:    int64(q.cfg.attemptCeiling()),
		ClaimLimit:        int64(limit),
		LeaseMicroseconds: lease.Microseconds(),
		LeasedBy:          &leasedBy,
	})
	if err != nil {
		return nil, platformerrors.Wrap(err, "leasing work queue items")
	}

	items := make([]Item[K], 0, len(rows))

	for i := range rows {
		item, decodeErr := q.claimedItem(rows[i].ItemKey, rows[i].Priority, rows[i].Attempts, leasedBy, rows[i].Reclaimed)
		if decodeErr != nil {
			return nil, decodeErr
		}

		items = append(items, item)
	}

	return items, nil
}

// claimedItem assembles one claimed row into the Item a caller is handed.
//
// A key that will not decode is the one failure here a caller cannot act on and
// must not be hidden: it means the table holds rows written under a different
// key type or codec, and every claim will keep leasing them. Failing the whole
// batch is the loud version of that, and the lease lapses on its own.
func (q *Queue[K]) claimedItem(encoded string, priority, attempts int64, leasedBy string, reclaimed bool) (Item[K], error) {
	key, err := q.codec.DecodeKey(encoded)
	if err != nil {
		return Item[K]{}, platformerrors.Wrapf(err, "decoding claimed work queue key %q", encoded)
	}

	return Item[K]{
		Key:       key,
		Priority:  int(priority),
		Attempts:  int(attempts),
		LeasedBy:  leasedBy,
		Reclaimed: reclaimed,
	}, nil
}

// Complete retires finished items: the lease is dropped and the item stops being
// claimable. Rows are marked rather than deleted so a duplicate or a gap can be
// investigated afterwards; Reap removes them once they age past
// Config.Retention.
//
// It takes the Items Claim handed out rather than bare keys, because an item is
// addressed by its key and the claim holding it together. A lease lapses on a
// worker that is merely slow, not dead, and by the time that worker finishes,
// somebody else may hold the item and be doing the work; a completion under the
// key alone would retire their item before the work happened — and their own
// Release would then be excluded as already-completed, so the item would be
// recorded done having never been done. Pass the Item back and the fence applies
// without anybody having to think about it.
//
// Items the queue does not hold, and items this claim no longer holds, are
// ignored rather than reported. A straggler whose lease lapsed, and whose item
// was completed by somebody else or removed outright, has nothing useful to do
// with an error.
//
// A lapsed lease nobody else took is still this claim's, and its completion
// still lands. The fence asks who holds the item, not whether the lease is
// fresh; refusing it would only mean doing the work again.
//
// Completing is idempotent, and re-enqueueing a completed key restarts it with a
// fresh attempt count.
func (q *Queue[K]) Complete(ctx context.Context, items ...Item[K]) error {
	ctx, op := q.o11y.Begin(ctx, observability.WithValue(itemCountKey, len(items)))
	defer op.End()

	affected, err := q.writeItems(ctx, "complete", items, func(keys, holders []string) (int64, error) {
		return q.q.CompleteItems(ctx, q.client.Writer(), workqueuedb.CompleteItemsParams{
			QueueName: q.cfg.Name,
			ItemKeys:  keys,
			LeasedBys: holders,
		})
	}, func(holder string, keys []string) (int64, error) {
		return q.split.CompleteItems(ctx, q.client.Writer(), workqueuesplitdb.CompleteItemsParams{
			QueueName: q.cfg.Name,
			LeasedBy:  &holder,
			ItemKeys:  keys,
		})
	})
	if err != nil {
		return op.Error(err, "completing work queue items")
	}

	q.completedCounter.Add(ctx, affected, q.attrs)
	q.reportFenced(ctx, op, "complete", len(items), affected)

	return nil
}

// Extend pushes the leases on claimed items out by lease, so a worker whose
// handler is slower than the lease it claimed under keeps the items it is
// working on. It reports how many of the items it named are still this claim's.
//
// It is the only method here a worker calls about work it has neither finished
// nor given up on, and it is what lets a lease be short while the work is long.
// Without it the lease has to be sized for the slowest item the queue will ever
// hold — and a lease that long leaves a dead worker's items parked for exactly
// that long, which is the trade this method removes.
//
// The horizon only moves forward: an extension shorter than what is left on the
// lease changes nothing, rather than pulling the lease in. Extending is
// therefore safe to repeat on a timer and safe to call with the same lease the
// claim was taken under, which is what Runner does.
//
// It takes the Items Claim handed out, for Complete's reason: an item is
// addressed by its key and the claim holding it together, so a straggler whose
// lease lapsed extends nothing rather than pinning an item its successor is
// working on to a claim nobody is working under. Completed items are skipped
// for the same reason Release skips them.
//
// The count is the fleet's health rather than a decision for the caller. An
// item this claim has lost is an item somebody else is already running, and
// stopping the handler would not un-run it — the work has to be idempotent
// either way, which is the bargain the whole package is written around. What a
// short count is worth is knowing: it means leases are shorter than the work,
// and it is counted and logged as such.
func (q *Queue[K]) Extend(ctx context.Context, lease time.Duration, items ...Item[K]) (int64, error) {
	ctx, op := q.o11y.Begin(ctx, observability.WithValues(map[string]any{
		itemCountKey: len(items),
		leaseKey:     lease.String(),
	}))
	defer op.End()

	if lease <= 0 {
		return 0, op.Error(ErrInvalidLease, "extending work queue leases")
	}

	affected, err := q.writeItems(ctx, "extend", items, func(keys, holders []string) (int64, error) {
		return q.q.ExtendItems(ctx, q.client.Writer(), workqueuedb.ExtendItemsParams{
			QueueName:         q.cfg.Name,
			LeaseMicroseconds: lease.Microseconds(),
			ItemKeys:          keys,
			LeasedBys:         holders,
		})
	}, func(holder string, keys []string) (int64, error) {
		return q.extendHeld(ctx, lease, holder, keys)
	})
	if err != nil {
		return 0, op.Error(err, "extending work queue leases")
	}

	op.Set(extendedKey, affected)
	q.extendedCounter.Add(ctx, affected, q.attrs)
	q.reportFenced(ctx, op, "extend", len(items), affected)

	return affected, nil
}

// reportFenced records the items a write did not match.
//
// Not an error, and not returned as one: an item the queue never held, one an
// operator removed, and one a second worker is now holding are all the same
// answer to the caller — the work either already happened or is happening
// elsewhere, and there is nothing else to do. What separates them is a rate. A
// fleet whose leases are shorter than its work does every item twice and shows
// up here, and these statements are the only ones that can see it.
func (q *Queue[K]) reportFenced(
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

	q.fencedCounter.Add(ctx, fenced, q.attrs)
	op.SpanOnly(fencedKey, fenced)
	q.o11y.Logger().WithValues(map[string]any{
		itemCountKey: asked,
		fencedKey:    fenced,
	}).Info("work queue " + label + " matched fewer items than it named; their leases are somebody else's now")
}

// Release hands claimed items back to the queue before their leases lapse,
// holding each for delay before it becomes claimable again and recording cause
// as the item's last error.
//
// A zero delay and a nil cause is the plain hand-back — "I am not going to get
// to this" — and needs no ceremony. A non-zero delay is how a caller backs off a
// failing item without a scheduler of its own; retry/config's DelayFor computes
// the same schedule the rest of this module retries on.
//
// Releasing is optional. An unreleased lease lapses and the item returns
// anyway, just later, which is why nothing here treats a failed Release as
// fatal. What it buys is the delay and the recorded reason: without it, a
// failing item comes straight back and spins against whatever it failed on.
//
// Items that have already been completed are skipped, so a late Release arriving
// after somebody else finished the work cannot resurrect it — and so are items
// this claim no longer holds, which is Complete's fence read the other way
// round: a straggler's hand-back would drop a lease a second worker is holding,
// put the item in front of a third while the second is still working on it, and
// overwrite that worker's record of why with one from an attempt nobody is
// waiting on. It takes Items for that reason.
func (q *Queue[K]) Release(ctx context.Context, delay time.Duration, cause error, items ...Item[K]) error {
	ctx, op := q.o11y.Begin(ctx, observability.WithValue(itemCountKey, len(items)))
	defer op.End()

	delay = max(delay, 0)

	lastError := truncatedCause(cause)

	affected, err := q.writeItems(ctx, "release", items, func(keys, holders []string) (int64, error) {
		return q.q.ReleaseItems(ctx, q.client.Writer(), workqueuedb.ReleaseItemsParams{
			QueueName:         q.cfg.Name,
			DelayMicroseconds: delay.Microseconds(),
			LastError:         lastError,
			ItemKeys:          keys,
			LeasedBys:         holders,
		})
	}, func(holder string, keys []string) (int64, error) {
		return q.split.ReleaseItems(ctx, q.client.Writer(), workqueuesplitdb.ReleaseItemsParams{
			DelayMicroseconds: delay.Microseconds(),
			LastError:         lastError,
			QueueName:         q.cfg.Name,
			LeasedBy:          &holder,
			ItemKeys:          keys,
		})
	})
	if err != nil {
		return op.Error(err, "releasing work queue items")
	}

	q.releasedCounter.Add(ctx, affected, q.attrs)
	q.reportFenced(ctx, op, "release", len(items), affected)

	return nil
}

// Remove drops items from the working set entirely, completed or not.
//
// It is how a queue shrinks: a key whose subject no longer exists should stop
// being scheduled, not be completed as though the work had been done. Removing
// an item somebody currently holds a lease on is allowed — their Complete simply
// matches nothing, exactly as it would after a lapsed lease.
func (q *Queue[K]) Remove(ctx context.Context, keys ...K) error {
	ctx, op := q.o11y.Begin(ctx, observability.WithValue(itemCountKey, len(keys)))
	defer op.End()

	affected, err := q.writeKeys(ctx, "remove", keys, func(encoded []string) (int64, error) {
		if q.split != nil {
			return q.split.RemoveItems(ctx, q.client.Writer(), workqueuesplitdb.RemoveItemsParams{
				QueueName: q.cfg.Name,
				ItemKeys:  encoded,
			})
		}

		return q.q.RemoveItems(ctx, q.client.Writer(), workqueuedb.RemoveItemsParams{
			QueueName: q.cfg.Name,
			ItemKeys:  encoded,
		})
	})
	if err != nil {
		return op.Error(err, "removing work queue items")
	}

	q.removedCounter.Add(ctx, affected, q.attrs)

	return nil
}

// Requeue hands stalled items back to the queue and reports how many it
// revived: their attempt counters go back to zero and they become claimable
// immediately.
//
// It is the way out of Config.MaxAttempts, and the only one. An item that has
// exhausted its attempts is excluded from every claim and stays in the table so
// that an operator can see what it died of; Enqueue will not revive it, because
// a re-enqueue of an outstanding item merges rather than restarts, and a ceiling
// that any read path's enqueue could lift would not be a ceiling. Call this once
// the cause is fixed.
//
// What it keeps is why it exists rather than a Remove followed by an Enqueue.
// The item's enqueued_at still says when the work was first asked for, its
// priority still says how urgent it was, and its last error still says what went
// wrong — the three facts a stalled row was kept around for, and the three a
// delete-then-insert throws away.
//
// It takes keys rather than Items, like Remove and unlike Complete and Release:
// an operator reviving work holds no claim on it. Reviving an item somebody
// currently holds a lease on is allowed and does not disturb the lease — an item
// can be leased and stalled at once, when the claim that reached the ceiling is
// still running, and that worker's outcome is still its own to report.
//
// Items that have already been completed are not matched, and neither are keys
// the queue has never heard of, which is what the returned count is for: an
// operator naming forty keys and reviving twelve has twenty-eight that are
// finished or gone. There is no other way to learn it — Stats.Stalled is an
// aggregate, and nothing here reads a single item.
func (q *Queue[K]) Requeue(ctx context.Context, keys ...K) (int64, error) {
	ctx, op := q.o11y.Begin(ctx, observability.WithValue(itemCountKey, len(keys)))
	defer op.End()

	affected, err := q.writeKeys(ctx, "requeue", keys, func(encoded []string) (int64, error) {
		if q.split != nil {
			return q.split.RequeueItems(ctx, q.client.Writer(), workqueuesplitdb.RequeueItemsParams{
				QueueName: q.cfg.Name,
				ItemKeys:  encoded,
			})
		}

		return q.q.RequeueItems(ctx, q.client.Writer(), workqueuedb.RequeueItemsParams{
			QueueName: q.cfg.Name,
			ItemKeys:  encoded,
		})
	})
	if err != nil {
		return 0, op.Error(err, "requeueing work queue items")
	}

	op.Set(requeuedKey, affected)

	if affected > 0 {
		q.requeuedCounter.Add(ctx, affected, q.attrs)

		// Revived items are claimable now, so whoever is parked on Wait should
		// hear about it for the same reason an enqueue notifies — otherwise the
		// work an operator just released waits out a poll interval. Nothing is
		// notified when nothing moved.
		q.notify(ctx)
	}

	return affected, nil
}

// Reap deletes completed items that have aged past Config.Retention, up to
// Config.ReapBatchSize of them, and reports how many it removed.
//
// It is a method rather than a loop this package runs, because a consumer
// already has a scheduler — see the jobs package — and a component that starts
// its own timers is a component that has to be told when to stop. Call it on a
// period comfortably shorter than the time it takes ReapBatchSize completions to
// accumulate; a return value equal to the batch size means the queue is falling
// behind on retention and the period is too long.
func (q *Queue[K]) Reap(ctx context.Context) (int64, error) {
	ctx, op := q.o11y.Begin(ctx)
	defer op.End()

	var affected int64

	err := q.retrier.Do(ctx, "reap", func() error {
		var execErr error

		if q.split != nil {
			affected, execErr = q.reapSplit(ctx)

			return execErr
		}

		affected, execErr = q.q.ReapCompletedItems(ctx, q.client.Writer(), workqueuedb.ReapCompletedItemsParams{
			QueueName:             q.cfg.Name,
			RetentionMicroseconds: q.cfg.Retention.Duration().Microseconds(),
			ReapLimit:             int64(q.cfg.ReapBatchSize),
		})
		if execErr != nil {
			return platformerrors.Wrap(execErr, "reaping completed work queue items")
		}

		return nil
	})
	if err != nil {
		return 0, op.Error(err, "reaping work queue items")
	}

	op.Set(reapedKey, affected)

	if affected > 0 {
		q.reapedCounter.Add(ctx, affected, q.attrs)
	}

	return affected, nil
}

// Stats reads the queue's shape and records it to the gauges.
//
// It is the health signal: nothing in this package fails loudly, so a queue that
// has stopped draining looks exactly like an idle one until somebody counts what
// is waiting. Sample it on a timer rather than per claim — every field is an
// aggregate over the queue, and at claim cadence the read costs more than the
// work it reports on.
func (q *Queue[K]) Stats(ctx context.Context) (Stats, error) {
	ctx, op := q.o11y.Begin(ctx)
	defer op.End()

	row, err := q.readStats(ctx)
	if err != nil {
		return Stats{}, op.Error(err, "reading work queue stats")
	}

	stats := Stats{
		Pending:   row.Pending,
		Ready:     row.Ready,
		Leased:    row.Leased,
		Stalled:   row.Stalled,
		Completed: row.Completed,
	}

	if row.OldestReadyMicroseconds > 0 {
		stats.OldestReadyAge = time.Duration(row.OldestReadyMicroseconds) * time.Microsecond
	}

	oldestSeconds := int64(stats.OldestReadyAge.Seconds())

	q.depthGauge.Record(ctx, stats.Pending, q.attrs)
	q.readyGauge.Record(ctx, stats.Ready, q.attrs)
	q.stalledGauge.Record(ctx, stats.Stalled, q.attrs)
	q.oldestReadyeAge.Record(ctx, oldestSeconds, q.attrs)

	op.SetValues(map[string]any{
		depthKey:       stats.Pending,
		readyKey:       stats.Ready,
		oldestReadyKey: oldestSeconds,
	})

	return stats, nil
}

// statsRow is the health read's row, which the two generated queriers declare
// field for field alike.
type statsRow workqueuedb.ReadQueueStatsRow

// readStats runs the health read against whichever corpus the queue was built
// over.
func (q *Queue[K]) readStats(ctx context.Context) (statsRow, error) {
	if q.split != nil {
		return q.readStatsSplit(ctx)
	}

	row, err := q.q.ReadQueueStats(ctx, q.client.Reader(), workqueuedb.ReadQueueStatsParams{
		QueueName:      q.cfg.Name,
		AttemptCeiling: int64(q.cfg.attemptCeiling()),
	})
	if err != nil {
		return statsRow{}, err
	}

	return statsRow(row), nil
}

// writeKeys is the shape a keyed writer shares: encode the keys, hand the
// encoded batch to write, run it with the retry wrapper, and report how many
// rows it touched.
//
// The keys are sorted before they are bound. That is the lock-ordering
// discipline, applied where the writers pass through it, so one added later
// inherits it rather than having to remember it — and the batch crosses the
// seam as one bound array, so the statement's text does not depend on how many
// keys are in it.
//
// Remove is the writer this shape still fits: an operator naming rows holds no
// claim on them. The two that report on a claim of their own go through
// writeItems, which binds the claim beside the key.
func (q *Queue[K]) writeKeys(
	ctx context.Context,
	label string,
	keys []K,
	write func(encoded []string) (int64, error),
) (int64, error) {
	if len(keys) == 0 {
		return 0, nil
	}

	encoded, err := encodeKeys(q.codec, keys)
	if err != nil {
		return 0, err
	}

	encoded = sortAndDedupe(encoded)

	var affected int64

	err = q.retrier.Do(ctx, label, func() error {
		var execErr error

		affected, execErr = write(encoded)

		return execErr
	})

	return affected, err
}

// writeItems is writeKeys for the three writers that report what became of a
// claim: it splits the batch into the two parallel arrays their Postgres
// statements bind and keeps the nth key and the nth holder one item.
//
// On MySQL and SQLite there are no arrays to keep parallel, and held is called
// instead, once per claim the batch names with that claim's keys — see byHolder.
// That is almost always once: a batch is what one Claim handed out. Each call is
// retried on its own, so a retry never re-runs a claim's write that already
// landed.
//
// The sort is the same lock-ordering discipline and is on the key, because the
// key is what the primary key orders by; the holder breaks the remaining ties so
// that two entries naming one key under two claims have a stable order rather
// than an arbitrary one. Both are carried together, so the split cannot mispair
// them.
func (q *Queue[K]) writeItems(
	ctx context.Context,
	label string,
	items []Item[K],
	write func(keys, holders []string) (int64, error),
	held func(holder string, keys []string) (int64, error),
) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}

	refs := make([]itemRef, 0, len(items))

	for i := range items {
		key, err := encodeKey(q.codec, items[i].Key)
		if err != nil {
			return 0, err
		}

		refs = append(refs, itemRef{key: key, leasedBy: items[i].LeasedBy})
	}

	refs = sortAndDedupeItems(refs)

	if q.split != nil {
		return q.writeHeld(ctx, label, refs, held)
	}

	keys := make([]string, 0, len(refs))
	holders := make([]string, 0, len(refs))

	for i := range refs {
		keys = append(keys, refs[i].key)
		holders = append(holders, refs[i].leasedBy)
	}

	var affected int64

	err := q.retrier.Do(ctx, label, func() error {
		var execErr error

		affected, execErr = write(keys, holders)

		return execErr
	})

	return affected, err
}

// writeHeld runs a claim writer's statement once per claim the batch names, and
// sums what they matched.
func (q *Queue[K]) writeHeld(
	ctx context.Context,
	label string,
	refs []itemRef,
	held func(holder string, keys []string) (int64, error),
) (int64, error) {
	holders, keys := byHolder(refs)

	var total int64

	for _, holder := range holders {
		var affected int64

		if err := q.retrier.Do(ctx, label, func() error {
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

// itemRef is one claimed item reduced to what the statements bind: the encoded
// key and the claim that fences it.
type itemRef struct {
	key      string
	leasedBy string
}

// truncatedCause renders a release's cause as the nullable text the statement
// binds. A plain hand-back has no error to record, and NULL is what "no error"
// means in that column — an empty string would be a recorded failure with
// nothing to say about itself.
//
// The bound is internal/pgretry's, not a second copy of it: what fits in a
// last_error column is the same fact for every table in this module that has
// one, and a pathological driver error bloating a row is the case it exists
// for.
func truncatedCause(cause error) *string {
	if cause == nil {
		return nil
	}

	truncated := platformerrors.TruncateError(cause, pgretry.MaxStoredErrLen)

	return &truncated
}
