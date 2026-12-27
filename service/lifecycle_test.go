package service

import (
	"context"
	"testing"

	"github.com/primandproper/platform-go/v15/metering"
	"github.com/primandproper/platform-go/v15/operations"
	operationscfg "github.com/primandproper/platform-go/v15/operations/config"
	"github.com/primandproper/platform-go/v15/outbox"
	"github.com/primandproper/platform-go/v15/saga"
	"github.com/primandproper/platform-go/v15/webhooks"
	"github.com/primandproper/platform-go/v15/workqueue"

	"github.com/primandproper/primitives-go/v3/analytics"
	analyticsmock "github.com/primandproper/primitives-go/v3/analytics/mock"
	"github.com/primandproper/primitives-go/v3/database"
	databasemock "github.com/primandproper/primitives-go/v3/database/mock"
	"github.com/primandproper/primitives-go/v3/distributedlock"
	distributedlockmock "github.com/primandproper/primitives-go/v3/distributedlock/mock"
	"github.com/primandproper/primitives-go/v3/featureflags"
	featureflagsmock "github.com/primandproper/primitives-go/v3/featureflags/mock"
	"github.com/primandproper/primitives-go/v3/jobs"
	"github.com/primandproper/primitives-go/v3/messagequeue"
	messagequeuemock "github.com/primandproper/primitives-go/v3/messagequeue/mock"
	"github.com/primandproper/primitives-go/v3/notifications/async"
	asyncnoop "github.com/primandproper/primitives-go/v3/notifications/async/noop"
	"github.com/primandproper/primitives-go/v3/ratelimiting"
	"github.com/primandproper/primitives-go/v3/secrets"
	grpcserver "github.com/primandproper/primitives-go/v3/server/grpc"
	httpserver "github.com/primandproper/primitives-go/v3/server/http"
	"github.com/primandproper/primitives-go/v3/uploads"
	uploadsmock "github.com/primandproper/primitives-go/v3/uploads/mock"

	"github.com/samber/do/v2"
	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
)

// fakeSecretSource and fakeRateLimiter stand in for the two components with no
// generated mock. Neither is called: the test they exist for is about where a
// component lands in the ordering, not what it does.
type fakeSecretSource struct{}

func (fakeSecretSource) GetSecret(context.Context, string) (string, error) { return "", nil }
func (fakeSecretSource) Close() error                                      { return nil }

type fakeRateLimiter struct{}

func (fakeRateLimiter) Allow(
	context.Context, string, ...ratelimiting.AllowOption,
) (ratelimiting.Decision, error) {
	return ratelimiting.Decision{Allowed: true}, nil
}

func (fakeRateLimiter) Close() error { return nil }

func TestNew_ordering(T *testing.T) {
	T.Parallel()

	T.Run("gives every registered component its place in the order", func(t *testing.T) {
		t.Parallel()

		// The ordering table, asserted in one place. Everything here is
		// registered directly rather than configured, because what is under
		// test is where each component lands on the way up and therefore on the
		// way down — not that its package can build one. The loops are
		// zero-valued for the same reason: nothing invokes them.
		notifier := asyncnoop.NewAsyncNotifier()

		i := do.New()
		do.ProvideValue[context.Context](i, t.Context())
		do.ProvideValue(i, &Config{Name: "example"})

		do.ProvideValue[database.Client](i, &databasemock.ClientMock{})
		do.ProvideValue[messagequeue.PublisherProvider](i, &messagequeuemock.PublisherProviderMock{})
		do.ProvideValue[messagequeue.ConsumerProvider](i, &messagequeuemock.ConsumerProviderMock{})
		do.ProvideValue[secrets.SecretSource](i, fakeSecretSource{})
		do.ProvideValue[uploads.UploadManager](i, &uploadsmock.UploadManagerMock{})
		do.ProvideValue[distributedlock.Locker](i, &distributedlockmock.LockerMock{})
		do.ProvideValue[ratelimiting.RateLimiter](i, fakeRateLimiter{})
		do.ProvideValue[analytics.EventReporter](i, &analyticsmock.EventReporterMock{})
		do.ProvideValue[featureflags.FeatureFlagManager](i, &featureflagsmock.FeatureFlagManagerMock{})
		do.ProvideValue[async.AsyncNotifier](i, notifier)

		do.ProvideValue(i, &outbox.Relay{})
		do.ProvideValue(i, &jobs.Pool{})
		do.ProvideValue(i, &jobs.Scheduler{})
		do.ProvideValue(i, &saga.Worker{})
		do.ProvideValue(i, &webhooks.Worker{})
		do.ProvideValue(i, &operations.Worker{})
		do.ProvideValue(i, &operations.Watcher{})

		do.ProvideValue(i, &metering.Flusher{})

		// Under its own key rather than its type, which is the registration
		// operationscfg.RegisterQueue makes and the reason this one cannot be
		// a do.ProvideValue like everything above it.
		do.ProvideNamedValue(i, operationscfg.QueueKey, &workqueue.Queue[string]{})

		do.ProvideValue[httpserver.Server](i, newFakeServer(&journal{}, "http"))
		do.ProvideValue(i, &grpcserver.Server{})

		svc, err := New(i, WithFlush("reminder queue", func(context.Context) error { return nil }))
		must.NoError(t, err)

		// Built first, released last: the database is at the head of the list
		// every loop above it can still reach on its way out.
		test.Eq(t, []string{
			"database client",
			"message queue publishers",
			"message queue consumers",
			"secret source",
			"upload manager",
			"distributed locker",
			"rate limiter",
			"analytics reporter",
			"feature flag manager",
			"async notifier",
		}, names(svc.closers))

		// Start order, which shutdown reverses.
		test.Eq(t, []string{
			"outbox relay",
			"jobs pool",
			"jobs scheduler",
			"saga worker",
			"webhooks worker",
			"operations worker",
			"operations watcher",
		}, names(svc.runners))

		// Both drains with no loop of their own, after the application's. The
		// operations queue is here because nothing else closes it: the injector
		// does not, since do recognizes a Shutdown method and a Queue spells
		// that Close.
		test.Eq(t, []string{"reminder queue", "metering flusher", "operations queue"}, names(svc.flushes))

		// Ingress last, so nothing can be asked for before it exists.
		test.Eq(t, []string{"HTTP server", "gRPC server"}, names(svc.servers))
	})
}

var (
	_ secrets.SecretSource     = fakeSecretSource{}
	_ ratelimiting.RateLimiter = fakeRateLimiter{}
)
