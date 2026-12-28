package seriescfg

import (
	"testing"
	"time"

	"github.com/primandproper/platform-go/v15/series"

	primitivesconfig "github.com/primandproper/primitives-go/v3/config"
	"github.com/primandproper/primitives-go/v3/database"
	"github.com/primandproper/primitives-go/v3/database/dialect"
	databasemock "github.com/primandproper/primitives-go/v3/database/mock"
	"github.com/primandproper/primitives-go/v3/distributedlock"
	"github.com/primandproper/primitives-go/v3/distributedlock/memory"
	"github.com/primandproper/primitives-go/v3/errors"

	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
)

// newClient returns a database.Client that answers Dialect and the clock, which
// is all NewStore reaches for.
func newClient(d dialect.Dialect) database.Client {
	return &databasemock.ClientMock{
		DialectFunc:     func() dialect.Dialect { return d },
		CurrentTimeFunc: time.Now,
	}
}

func newLocker(t *testing.T) distributedlock.ScopedLocker {
	t.Helper()

	raw, err := memory.NewLocker()
	must.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })

	scoped, err := distributedlock.NewScopedLocker(raw)
	must.NoError(t, err)

	return scoped
}

func TestConfig_EnsureDefaults(t *testing.T) {
	t.Parallel()

	cfg := &Config{}
	cfg.EnsureDefaults()
	test.EqOp(t, series.DefaultTablePrefix, cfg.TablePrefix)
	test.EqOp(t, series.DefaultHorizon, cfg.Worker.Horizon.Duration())
	test.EqOp(t, series.DefaultLockKey, cfg.Worker.LockKey)

	set := &Config{TablePrefix: "app", Worker: series.WorkerConfig{Horizon: primitivesconfig.Duration(time.Hour)}}
	set.EnsureDefaults()
	test.EqOp(t, "app", set.TablePrefix)
	test.EqOp(t, time.Hour, set.Worker.Horizon.Duration())
}

func TestConfig_Validate(T *testing.T) {
	T.Parallel()

	T.Run("accepts a renderable prefix and a defaulted worker", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{TablePrefix: "app"}
		cfg.EnsureDefaults()

		must.NoError(t, cfg.ValidateWithContext(t.Context()))
	})

	T.Run("refuses a prefix that cannot render", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{TablePrefix: "app_"}
		cfg.EnsureDefaults()

		test.Error(t, cfg.ValidateWithContext(t.Context()))
	})

	T.Run("validates the worker's half", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{Worker: series.WorkerConfig{Horizon: primitivesconfig.Duration(time.Hour), Refill: primitivesconfig.Duration(2 * time.Hour)}}
		cfg.EnsureDefaults()

		test.Error(t, cfg.ValidateWithContext(t.Context()))
	})
}

func TestNewStore(T *testing.T) {
	T.Parallel()

	T.Run("builds a store from a zero config", func(t *testing.T) {
		t.Parallel()

		store, err := NewStore(t.Context(), &Config{}, newClient(dialect.Postgres))
		must.NoError(t, err)
		test.NotNil(t, store)
	})

	T.Run("a nil config is refused", func(t *testing.T) {
		t.Parallel()

		_, err := NewStore(t.Context(), nil, newClient(dialect.Postgres))
		test.ErrorIs(t, err, errors.ErrNilInputParameter)
	})

	// A nil concrete store must not come back as a non-nil interface.
	T.Run("a failed build is a nil store", func(t *testing.T) {
		t.Parallel()

		store, err := NewStore(t.Context(), &Config{}, nil)
		test.ErrorIs(t, err, series.ErrNilDatabaseClient)
		test.Nil(t, store)
	})
}

func TestNewWorker(T *testing.T) {
	T.Parallel()

	T.Run("builds a worker and its store", func(t *testing.T) {
		t.Parallel()

		worker, store, err := NewWorker(t.Context(), &Config{}, newClient(dialect.SQLite), newLocker(t),
			WithWorkerOptions(series.WithWorkerClock(nil)))
		must.NoError(t, err)
		test.NotNil(t, worker)
		test.NotNil(t, store)
	})

	T.Run("a nil locker is refused", func(t *testing.T) {
		t.Parallel()

		_, _, err := NewWorker(t.Context(), &Config{}, newClient(dialect.SQLite), nil)
		test.ErrorIs(t, err, series.ErrNilLocker)
	})

	T.Run("a nil config is refused", func(t *testing.T) {
		t.Parallel()

		_, _, err := NewWorker(t.Context(), nil, newClient(dialect.SQLite), newLocker(t))
		test.ErrorIs(t, err, errors.ErrNilInputParameter)
	})
}
