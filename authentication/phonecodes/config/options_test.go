package phonecodescfg

import (
	"testing"

	"github.com/primandproper/platform-go/v15/authentication/phonecodes"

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

	T.Run("options apply in order", func(t *testing.T) {
		t.Parallel()

		// So a caller can hand over its pillars and then leave one component
		// unmetered.
		pillars := &observability.Pillars{
			Logger:          loggingnoop.NewLogger(),
			TracerProvider:  tracingnoop.NewTracerProvider(),
			MetricsProvider: metricsnoop.NewMetricsProvider(),
		}

		o := newOptions([]Option{WithPillars(pillars), WithMetricsProvider(nil)})

		test.Eq(t, pillars.Logger, o.logger)
		test.Nil(t, o.metricsProvider)
	})

	T.Run("store options accumulate", func(t *testing.T) {
		t.Parallel()

		o := newOptions([]Option{
			WithStoreOptions(phonecodes.WithTablePrefix("a")),
			WithStoreOptions(phonecodes.WithTablePrefix("b")),
		})

		test.SliceLen(t, 2, o.store)
	})
}
