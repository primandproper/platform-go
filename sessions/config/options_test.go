package sessionscfg

import (
	"testing"

	"github.com/primandproper/platform-go/v15/sessions"
	sessionscache "github.com/primandproper/platform-go/v15/sessions/cache"
	sessionsdatabase "github.com/primandproper/platform-go/v15/sessions/database"
	sessionshttp "github.com/primandproper/platform-go/v15/sessions/http"

	"github.com/primandproper/primitives-go/v3/observability"
	"github.com/primandproper/primitives-go/v3/observability/logging"
	loggingnoop "github.com/primandproper/primitives-go/v3/observability/logging/noop"
	"github.com/primandproper/primitives-go/v3/observability/metrics"
	metricsnoop "github.com/primandproper/primitives-go/v3/observability/metrics/noop"
	"github.com/primandproper/primitives-go/v3/observability/tracing"
	tracingnoop "github.com/primandproper/primitives-go/v3/observability/tracing/noop"

	"github.com/shoenig/test"
)

func TestOptions(T *testing.T) {
	T.Parallel()

	T.Run("each option sets the field it names", func(t *testing.T) {
		t.Parallel()

		var logger logging.Logger = loggingnoop.NewLogger()
		tracerProvider := tracingnoop.NewTracerProvider()
		metricsProvider := metricsnoop.NewMetricsProvider()

		o := newOptions([]Option{
			WithLogger(logger),
			WithTracerProvider(tracerProvider),
			WithMetricsProvider(metricsProvider),
		})

		test.Eq(t, logger, o.logger)
		test.Eq[tracing.Provider](t, tracerProvider, o.tracerProvider)
		test.Eq[metrics.Provider](t, metricsProvider, o.metricsProvider)
	})

	T.Run("nil options are ignored", func(t *testing.T) {
		t.Parallel()

		o := newOptions([]Option{nil})

		test.Nil(t, o.logger)
		test.Nil(t, o.tracerProvider)
		test.Nil(t, o.metricsProvider)
	})

	T.Run("WithPillars supplies every dependency this package takes", func(t *testing.T) {
		t.Parallel()

		pillars := &observability.Pillars{
			Logger:          loggingnoop.NewLogger(),
			TracerProvider:  tracingnoop.NewTracerProvider(),
			MetricsProvider: metricsnoop.NewMetricsProvider(),
		}

		o := newOptions([]Option{WithPillars(pillars)})

		test.Eq(t, pillars.Logger, o.logger)
		test.Eq(t, pillars.TracerProvider, o.tracerProvider)
		test.Eq(t, pillars.MetricsProvider, o.metricsProvider)
	})

	T.Run("a nil Pillars attaches nothing", func(t *testing.T) {
		t.Parallel()

		o := newOptions([]Option{WithPillars(nil)})

		test.Nil(t, o.logger)
		test.Nil(t, o.tracerProvider)
		test.Nil(t, o.metricsProvider)
	})

	T.Run("a later option overrides what the pillars supplied", func(t *testing.T) {
		t.Parallel()

		// Options apply in order, which is what lets a caller hand over its
		// pillars and then opt one component out.
		o := newOptions([]Option{
			WithPillars(&observability.Pillars{
				Logger:          loggingnoop.NewLogger(),
				TracerProvider:  tracingnoop.NewTracerProvider(),
				MetricsProvider: metricsnoop.NewMetricsProvider(),
			}),
			WithMetricsProvider(nil),
		})

		test.Nil(t, o.metricsProvider)
		test.NotNil(t, o.logger)
		test.NotNil(t, o.tracerProvider)
	})

	// Go allows one variadic per function and that slot belongs to this
	// package's own Option, so everything bound for a component this
	// constructor builds arrives through its own accumulating slice.
	T.Run("the pass-through options accumulate in call order", func(t *testing.T) {
		t.Parallel()

		o := newOptions([]Option{
			WithStoreOptions(sessions.WithIdleTimeout(0)),
			WithStoreOptions(sessions.WithAbsoluteTimeout(0)),
			WithManagerOptions(sessionshttp.WithCookieName("sid")),
			WithCacheBackendOptions(sessionscache.WithLogger(nil)),
			WithDatabaseBackendOptions(sessionsdatabase.WithCodec(nil)),
		})

		test.SliceLen(t, 2, o.store)
		test.SliceLen(t, 1, o.manager)
		test.SliceLen(t, 1, o.cacheBackend)
		test.SliceLen(t, 1, o.databaseBackend)
	})
}
