package service

import (
	"context"
	"reflect"
	"sync"
	"time"

	dataprivacycfg "github.com/primandproper/platform-go/v16/dataprivacy/config"
	"github.com/primandproper/platform-go/v16/metering"
	"github.com/primandproper/platform-go/v16/operations"
	operationscfg "github.com/primandproper/platform-go/v16/operations/config"
	"github.com/primandproper/platform-go/v16/outbox"
	"github.com/primandproper/platform-go/v16/recording"
	"github.com/primandproper/platform-go/v16/saga"
	"github.com/primandproper/platform-go/v16/webhooks"

	"github.com/primandproper/primitives-go/v3/analytics"
	"github.com/primandproper/primitives-go/v3/config/injection"
	"github.com/primandproper/primitives-go/v3/database"
	"github.com/primandproper/primitives-go/v3/distributedlock"
	platformerrors "github.com/primandproper/primitives-go/v3/errors"
	"github.com/primandproper/primitives-go/v3/featureflags"
	"github.com/primandproper/primitives-go/v3/healthcheck"
	"github.com/primandproper/primitives-go/v3/jobs"
	"github.com/primandproper/primitives-go/v3/messagequeue"
	"github.com/primandproper/primitives-go/v3/notifications/async"
	"github.com/primandproper/primitives-go/v3/observability"
	"github.com/primandproper/primitives-go/v3/observability/logging"
	"github.com/primandproper/primitives-go/v3/ratelimiting"
	"github.com/primandproper/primitives-go/v3/secrets"
	grpcserver "github.com/primandproper/primitives-go/v3/server/grpc"
	httpserver "github.com/primandproper/primitives-go/v3/server/http"
	"github.com/primandproper/primitives-go/v3/uploads"

	"github.com/samber/do/v2"
)

// Service is a composed service's lifecycle: everything the config named, built
// in the order a service has to come up and held in the order it has to go
// down.
//
// It is not a second injector and not a registry. Every component it holds is
// still individually invocable from the injector it was built from — Service
// keeps a reference only because a shutdown ordering has to be written down
// somewhere, and the injector's own dependency graph does not know that the
// outbox relay has to outlive the HTTP server.
type Service struct {
	logger      logging.Logger
	shutdownErr error
	pillars     *observability.Pillars

	// Each slice is stored in startup order and walked backwards on the way
	// out, so adding a component in the right place is the whole of getting its
	// shutdown right.
	closers []named[func(context.Context) error]
	runners []named[Runner]
	flushes []named[func(context.Context) error]
	servers []named[Server]

	// poolGroup is the application's *jobs.PoolGroup, when it registered one.
	// It is also in runners, which close it; it is held here as well because
	// it is the one loop whose start can fail, and Run starts it by name rather
	// than by asking every runner whether it has a Start.
	poolGroup *poolGroupRunner

	// surfaces is what RegisterTransports mounted, in mount order. It is not a
	// lifecycle slot: a surface has nothing to start and nothing to close, and
	// the server it is mounted on owns both. It is held because what a service
	// serves is worth being able to read off the service.
	surfaces []string

	shutdownTimeout time.Duration

	shutdownOnce sync.Once
}

// New assembles the lifecycle of the service registered with i.
//
// It builds everything Register registered, and it builds all of it here.
// do.Provide is lazy, so without that a database whose credentials are wrong —
// or an EMAIL_PROVIDER somebody spelled sendgird — is a process that starts,
// reports ready, and fails on its first request. There is no list of exceptions:
// a component with nothing to start and nothing to close is still built, because
// the question this answers is whether it can be built at all.
//
// The lifecycle itself is the ordered part, and it is what the slots below
// collect: the infrastructure clients, the platform clients that hold a
// connection, the background loops, and the servers last — nothing binds a
// listener before what it will serve from exists. Everything else is built
// afterwards, in an order that decides nothing.
//
// Everything is resolved optionally, which keeps this a walk of what the config
// named rather than a list of what a service must have: a subsystem nobody
// configured was never registered and contributes nothing, while a subsystem
// that was registered and cannot be built is returned as an error.
//
// Two consequences of building all of it, stated rather than discovered:
//
//   - Startup does more work. It is bounded — constructing providers and stores,
//     and nothing beyond what each constructor already does — and it is paid
//     once per process.
//   - A component that cannot be built at the moment of startup for a transient
//     reason fails the boot. That is the intended trade: a service that cannot
//     reach its dependencies should fail its start rather than its first
//     request.
//
// New starts nothing and blocks on nothing. Run does both.
//
// Prerequisites: the injector must be one Register has run against, since New
// reads *Config from it, and must already carry the application's own types —
// a gRPC server with no registered handlers is a wiring error New reports here
// rather than at the first RPC, and so is a comments store configured with no
// comments.Targets to resolve. Both come back as an error naming the subsystem
// that could not be built and the registration it was missing, which is the pair
// a consumer needs: the application-supplied types are the ones most likely to
// be absent, and the name of the one that is absent is the whole fix.
func New(i do.Injector, opts ...Option) (*Service, error) {
	o := newOptions(opts)

	cfg, err := do.Invoke[*Config](i)
	if err != nil {
		return nil, platformerrors.Wrap(err, "invoking the service config")
	}

	pillars, err := observability.InvokePillars(i)
	if err != nil {
		return nil, platformerrors.Wrap(err, "invoking the observability pillars")
	}

	svc := &Service{
		logger:          logging.NewNamedLogger(pillars.Logger, cfg.Name),
		pillars:         pillars,
		shutdownTimeout: cfg.ShutdownTimeout.Duration(),
	}

	// A Config that was validated has a timeout; one assembled in code and
	// handed straight to Register has whatever the caller left there, and a
	// zero budget would turn every shutdown into an immediate deadline.
	if svc.shutdownTimeout == 0 {
		svc.shutdownTimeout = DefaultShutdownTimeout
	}

	r := &resolver{i: i}

	svc.resolveInfrastructure(r)
	svc.resolveClients(r)
	svc.resolveHealth(r, o.healthChecks)
	svc.resolveRunners(r)

	// Application drains go first in their slot: one may write into a drain
	// platform runs, and none of platform's writes into one of them.
	svc.flushes = append(svc.flushes, o.flushes...)
	svc.resolveFlushes(r)
	svc.resolveServers(r)
	resolveRegistered(r)

	if r.err != nil {
		return nil, r.err
	}

	if err = svc.noteRecording(i, cfg); err != nil {
		return nil, err
	}

	// Application loops go last, so they stop first: one that writes outbox
	// rows or enqueues jobs has to be finished before the relay and the pool it
	// was writing into are.
	svc.runners = append(svc.runners, o.runners...)

	return svc, nil
}

// noteRecording says, once, that a service keeping an audit log records
// nothing beside its writes.
//
// It is the one configuration in which that is a surprise rather than a choice.
// A service with Audit configured has a log, and a reader of the log will take
// the absence of an entry for a write as the absence of the write; but a store's
// entries are written through a recording.Recorder, and Register builds one
// only beside Webhooks and Outbox, which carry the event a Recorder writes with
// every entry. A Recorder the application registered by hand counts, so the
// notice is about what the container holds and not about which blocks are set.
//
// A warning and not a refusal, because a service that writes its own entries
// through audit.Recorder and none of platform's stores' is configured
// correctly, and New cannot tell it from one that forgot. The one refusal is a
// Recorder that is registered and does not build: that is a deployment that
// asked to record and cannot, and the stores it feeds would have failed New
// with the same error had any of them been resolved first.
func (s *Service) noteRecording(i do.Injector, cfg *Config) error {
	if cfg.Audit == nil {
		return nil
	}

	recorder, err := injection.InvokeOptional[*recording.Recorder](i)
	if err != nil {
		return platformerrors.Wrap(err, "building the recording.Recorder audit records through")
	}

	if recorder != nil {
		return nil
	}

	s.logger.WithValues(map[string]any{
		"webhooks_configured": cfg.Webhooks != nil,
		"outbox_configured":   cfg.Outbox != nil,
	}).Warn("audit is configured and platform store writes record no audit entry: " +
		"recording is on only when webhooks and outbox are configured beside audit")

	return nil
}

// resolver walks the injector and remembers the first failure, so a startup
// sequence reads as the list of what a service is made of rather than as a
// stack of identical error checks.
type resolver struct {
	i   do.Injector
	err error
}

// resolve hands fn whatever the injector can build for T, and nothing at all
// when nobody registered one.
//
// The optional invoke is what keeps New a walk of the config: absence is what a
// nil sub-config already means and is not a failure, while a component that was
// registered and cannot be built is.
func resolve[T any](r *resolver, fn func(T)) {
	if r.err != nil {
		return
	}

	v, err := injection.InvokeOptional[T](r.i)
	if err != nil {
		r.err = platformerrors.Wrapf(err, "invoking %s", do.NameOf[T]())

		return
	}

	if isAbsent(v) {
		return
	}

	fn(v)
}

// isAbsent reports whether v is what InvokeOptional yields for a service nobody
// registered.
//
// That zero value is a nil interface for the interface-typed components and a
// typed nil pointer for the rest. Only reflection reads those two as the same
// nil; `any(v) == nil` reads the second as a live component and hands shutdown a
// nil receiver.
func isAbsent[T any](v T) bool {
	return reflect.ValueOf(&v).Elem().IsZero()
}

// resolveInfrastructure collects the clients everything else is built on.
//
// They are appended in the order they come up, which reversed is the order they
// are closed — so the database client, which every loop above it can still
// touch on its way out, is the last thing released.
func (s *Service) resolveInfrastructure(r *resolver) {
	resolve(r, func(c database.Client) { s.addCloser("database client", closeErr(c)) })
	resolve(r, func(p messagequeue.PublisherProvider) { s.addCloser("message queue publishers", closeVoid(p)) })
	resolve(r, func(c messagequeue.ConsumerProvider) { s.addCloser("message queue consumers", closeVoid(c)) })
	resolve(r, func(src secrets.SecretSource) { s.addCloser("secret source", closeErr(src)) })
	resolve(r, func(m uploads.UploadManager) { s.addCloser("upload manager", closeErr(m)) })
	resolve(r, func(a *dataprivacycfg.ArtifactStorage) { s.addCloser("data privacy artifact storage", closeErr(a)) })
	resolve(r, func(l distributedlock.Locker) { s.addCloser("distributed locker", closeErr(l)) })
	resolve(r, func(l ratelimiting.RateLimiter) { s.addCloser("rate limiter", closeErr(l)) })
}

// resolveClients collects the request-path clients that hold a connection or
// buffer something. They are the last things built and the first ones released,
// because everything below them can still report, flag, or notify while it
// shuts down.
func (s *Service) resolveClients(r *resolver) {
	resolve(r, func(rep analytics.EventReporter) { s.addCloser("analytics reporter", rep.Shutdown) })
	resolve(r, func(m featureflags.FeatureFlagManager) { s.addCloser("feature flag manager", m.Shutdown) })
	resolve(r, func(n async.AsyncNotifier) { s.addCloser("async notifier", closeErr(n)) })
}

// resolveHealth joins the application's own checks to the registry Register
// built, which by now holds a checker for every piece of infrastructure the
// config named.
//
// It happens before the servers are resolved so that nothing can bind a listener
// serving a readiness answer that is still missing half its checks — even for
// the moment between.
//
// A registry the injector cannot produce is a failure rather than a shrug: the
// checks were handed over to be answered, and a service that reports ready
// without ever running them is lying about the one thing it was asked.
func (s *Service) resolveHealth(r *resolver, checks []healthcheck.Checker) {
	if len(checks) == 0 {
		return
	}

	var joined bool

	resolve(r, func(registry healthcheck.Registry) {
		joined = true

		for _, check := range checks {
			registry.Register(check)
		}
	})

	if r.err == nil && !joined {
		r.err = platformerrors.New("joining the application's health checks: no health registry is registered")
	}
}

// resolveRunners collects the background loops in start order.
//
// Start order is dependency order, and shutdown walks it backwards, which is
// what makes each loop's last cycle mean something:
//
//   - The outbox relay is first up and therefore last down. It is the drain
//     every other loop writes into, so it has to go on polling while they stop
//     and write their last rows — which is exactly what its Run taking no
//     context was for.
//   - The jobs pool, and the application's pool group beside it, are up before
//     the scheduler that enqueues into them, so the scheduler stops producing
//     before the pools stop consuming. The scheduler is handed the
//     application's []jobs.Job here too, since Register has to precede Run.
//   - The saga worker writes outbox rows, so it stops while the relay is still
//     draining.
//   - The remaining loops own their own tables and depend on nothing above
//     them, so their order among themselves is stable rather than meaningful.
//   - The operations watcher is last and therefore first down, which is the one
//     end of this list that is meaningful rather than stable. It is a read-side
//     loop, nothing downstream of it produces anything, and its subscribers
//     reach it through ingress that Shutdown has already drained by the time it
//     is closed — so closing it early ends the subscriptions of connections that
//     are already gone rather than cutting off ones still being served.
//
// The audit log's retention sweep is not here. It is a retention.Policy run by
// the jobs scheduler, so it is already governed by the scheduler's place in
// this order rather than by a loop of its own.
func (s *Service) resolveRunners(r *resolver) {
	resolve(r, func(relay *outbox.Relay) { s.addRunner("outbox relay", relay) })
	resolve(r, func(p *jobs.Pool) { s.addRunner("jobs pool", p) })
	s.resolvePoolGroup(r)
	s.resolveScheduler(r)
	resolve(r, func(w *saga.Worker) { s.addRunner("saga worker", w) })
	resolve(r, func(w *webhooks.Worker) { s.addRunner("webhooks worker", w) })
	resolve(r, func(w *operations.Worker) { s.addRunner("operations worker", newOperationsRunner(w)) })
	resolve(r, func(w *operations.Watcher) { s.addRunner("operations watcher", newWatcherRunner(w)) })
}

// resolveFlushes collects the drains that have no loop of their own and have to
// happen once, on the way out, after every producer has stopped.
//
// There are three, and none is a loop for the same reason: a Runner's Close is
// where a single-shot drain belongs when there is a loop to hang it on, which is
// why eventcapture.Recorder — the third buffered thing in this module — is not
// here. It drains and closes its sink inside its own Close and rides along as a
// Runner. An application's single-shot drain belongs there for the same reason
// when nothing feeds it but its own loop; one a platform loop feeds — a batcher
// the scheduler enqueues into — joins this slot through WithFlush instead.
//
// The search index registry is the third: its stamp buffers belong to no loop,
// and the pool group whose handlers fill them is a runner, so it has closed by
// the time this slot runs.
//
// They are independent of each other, so the order between them is stable
// rather than meaningful. What is meaningful is the slot: flushes run after the
// runners close, which is what "after every producer has stopped" buys.
func (s *Service) resolveFlushes(r *resolver) {
	resolve(r, func(f *metering.Flusher) {
		s.addFlush("metering flusher", func(ctx context.Context) error {
			// The pass is leased and idempotency-keyed, so a final flush that
			// races the next replica's scheduled one bills nobody twice. What
			// it buys is that usage recorded in the last minutes of a process
			// does not wait for another replica's next tick.
			_, err := f.Flush(ctx)

			return err
		})
	})

	s.resolveOperationsQueue(r)
	s.resolveSearchIndexing(r)
}

// resolveOperationsQueue joins the operations work queue's final flush.
//
// The queue is the one component this module registers under a name rather than
// a type — see operationscfg.QueueKey — so it cannot travel through resolve,
// which resolves what do.NameOf says. This is that function's body against the
// named key, and it draws the same distinction, in the two calls the named form
// takes to draw it: nobody registered one is an absence, and one that failed to
// build is an error.
//
// It is a flush rather than a closer because what Close does here is drain: the
// queue's enqueue batcher holds whatever is still accumulating, and closing it
// writes that out so an Enqueue caught by shutdown gets an answer instead of
// waiting on its own deadline. Running it in the flush slot puts it after both
// operations loops have stopped, which is the only placement that is right
// regardless of whether the worker enqueues anything itself — and Close only
// ends Enqueue, so a drain still finishing underneath it is unaffected.
func (s *Service) resolveOperationsQueue(r *resolver) {
	if r.err != nil || !operationscfg.QueueRegistered(r.i) {
		return
	}

	queue, err := operationscfg.InvokeQueue(r.i)
	if err != nil {
		r.err = platformerrors.Wrapf(err, "invoking %s", operationscfg.QueueKey)

		return
	}

	s.addFlush("operations queue", queue.Close)
}

// resolveServers collects ingress last, so that by the time anything can accept
// a request every client and loop it will reach already exists.
//
// The transports come first within it, and this is the one place they are
// built. RegisterTransports runs after Register has recorded what it
// registered, so the surfaces are not among the names resolveRegistered
// replays; without this line a service would boot clean and discover a
// misconfigured surface at the first request, which is the failure New exists
// to move to startup.
//
// Before the servers, rather than after, so the routes are on the router before
// the server is built over it. That ordering is for a determinate OpenAPI
// document rather than for correctness — the HTTP server reads the router's
// handler when it serves, not when it is built — but a document whose paths
// depend on resolution order is a document that changes between boots.
//
// The gRPC-web route goes on after the surfaces, and so after the gRPC server
// it serves is built from them. It records no OpenAPI operation, so its place
// is for the reading rather than the document: every route is on the router
// before the server that serves it exists.
func (s *Service) resolveServers(r *resolver) {
	resolve(r, func(mounted *mountedTransports) { s.surfaces = mounted.names })
	resolve(r, func(*grpcWebMount) {})
	resolve(r, func(srv httpserver.Server) { s.addServer("HTTP server", srv) })
	resolve(r, func(srv *grpcserver.Server) { s.addServer("gRPC server", srv) })
}

// resolveRegistered builds everything else Register registered.
//
// The slots above collect what a lifecycle is made of, which is a third of what
// a config names: the stores and the providers have nothing to start and nothing
// to close, so none of them appear there — and until this ran, none of them were
// built either. That is the whole of how EMAIL_PROVIDER=sendgird booted clean.
//
// It holds nothing and orders nothing. Everything with a shutdown obligation is
// already held above, in the order it has to go down; what this adds is the
// other half of the same guarantee, which is that the component exists at all.
// It runs last for that reason: a component here that something above depends on
// was built by that something and is cached, so the order within this set
// decides nothing, while the order above decides how the service comes down.
//
// The names come from Register rather than from a roster kept here, so this is
// every type the config named and not the ones somebody remembered to list —
// see registrations.
//
// What it reports, and what it cannot. A provider whose own dependencies are
// missing returns them from here as an error naming both ends — the subsystem
// being built, and the registration it wanted — because the config packages
// resolve theirs with do.Invoke and hand the failure back.
//
// They did not always, and the difference is smaller than it looks: do recovers
// any panic a provider raises and returns it as an error, so the do.MustInvoke
// those packages used to call arrived here as an error too, and errors.Is still
// matched do.ErrServiceNotFound through it. What the explicit invoke buys is
// that the expected failure is a return rather than a recovered panic — the
// error is the one the provider chose to give, on the path every other failure
// in this walk takes.
//
// That recover is still underneath, and it is worth knowing what it does with
// the failures nobody planned: a nil map write inside somebody's constructor
// reaches this walk as the string "assignment to entry in nil map", with no
// stack and no type, because do caught it three frames down. Nothing here can
// improve on that from the outside, and nothing here adds a recover of its own
// on top of it.
func resolveRegistered(r *resolver) {
	resolve(r, func(reg registrations) {
		for _, name := range reg.names {
			if _, err := do.InvokeNamed[any](r.i, name); err != nil {
				r.err = platformerrors.Wrapf(err, "invoking %s", name)

				return
			}
		}
	})
}

func (s *Service) addCloser(name string, release func(context.Context) error) {
	s.closers = append(s.closers, named[func(context.Context) error]{name: name, v: release})
}

func (s *Service) addFlush(name string, flush func(context.Context) error) {
	s.flushes = append(s.flushes, named[func(context.Context) error]{name: name, v: flush})
}

func (s *Service) addRunner(name string, runner Runner) {
	s.runners = append(s.runners, named[Runner]{name: name, v: runner})
}

func (s *Service) addServer(name string, server Server) {
	s.servers = append(s.servers, named[Server]{name: name, v: server})
}

// closeErr and closeVoid adapt the two Close shapes this module's clients have
// to the one shape shutdown runs. Neither takes the context, which is honest:
// releasing a pool or a bucket handle is not cancellable, and pretending
// otherwise would suggest the shutdown budget bounds it.
func closeErr(c interface{ Close() error }) func(context.Context) error {
	return func(context.Context) error { return c.Close() }
}

func closeVoid(c interface{ Close() }) func(context.Context) error {
	return func(context.Context) error {
		c.Close()

		return nil
	}
}
