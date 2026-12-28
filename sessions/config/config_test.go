package sessionscfg

import (
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/primandproper/platform-go/v15/sessions"
	sessionsdatabase "github.com/primandproper/platform-go/v15/sessions/database"
	"github.com/primandproper/platform-go/v15/sessions/database/migrations"
	sessionshttp "github.com/primandproper/platform-go/v15/sessions/http"

	cachecfg "github.com/primandproper/primitives-go/v3/cache/config"
	"github.com/primandproper/primitives-go/v3/clock"
	clockmock "github.com/primandproper/primitives-go/v3/clock/mock"
	"github.com/primandproper/primitives-go/v3/config"
	"github.com/primandproper/primitives-go/v3/cookies"
	"github.com/primandproper/primitives-go/v3/cryptography/encryption"
	"github.com/primandproper/primitives-go/v3/cryptography/encryption/aes"
	"github.com/primandproper/primitives-go/v3/database"
	"github.com/primandproper/primitives-go/v3/database/dialect"
	"github.com/primandproper/primitives-go/v3/database/sqlite"
	"github.com/primandproper/primitives-go/v3/errors"
	"github.com/primandproper/primitives-go/v3/pointer"

	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
)

// principal is the payload the tests store.
type principal struct {
	UserID string
}

// memoryConfig is the smallest working cache-backed configuration.
func memoryConfig() *Config {
	return &Config{
		Provider: ProviderCache,
		Cache:    cachecfg.Config{Provider: cachecfg.ProviderMemory, Expiry: pointer.To(config.Duration(time.Hour))},
	}
}

// newTestClient builds a SQLite client with the session table created.
func newTestClient(t *testing.T, prefix string) database.Client {
	t.Helper()

	client, err := sqlite.NewDatabaseClient(t.Context(),
		&testClientConfig{connectionString: filepath.Join(t.TempDir(), "sessions.db")})
	must.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	stmts, err := migrations.Statements(dialect.SQLite, prefix)
	must.NoError(t, err)

	for _, stmt := range stmts {
		_, execErr := client.Writer().ExecContext(t.Context(), stmt)
		must.NoError(t, execErr)
	}

	return client
}

// testClientConfig is the minimum database.ClientConfig a SQLite client needs.
type testClientConfig struct {
	connectionString string
}

var _ database.ClientConfig = (*testClientConfig)(nil)

func (c *testClientConfig) GetReadConnectionString() string   { return c.connectionString }
func (c *testClientConfig) GetWriteConnectionString() string  { return c.connectionString }
func (c *testClientConfig) GetMaxPingAttempts() uint64        { return 3 }
func (c *testClientConfig) GetPingWaitPeriod() time.Duration  { return time.Millisecond }
func (c *testClientConfig) GetMaxIdleConns() int              { return 2 }
func (c *testClientConfig) GetMaxOpenConns() int              { return 1 }
func (c *testClientConfig) GetConnMaxLifetime() time.Duration { return time.Minute }
func (c *testClientConfig) GetLogQueries() bool               { return false }

func TestConfig_EnsureDefaults(T *testing.T) {
	T.Parallel()

	T.Run("fills in the timeouts, provider, and cookie name", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{}
		cfg.EnsureDefaults()

		test.EqOp(t, ProviderCache, cfg.Provider)
		test.EqOp(t, sessions.DefaultAbsoluteTimeout, cfg.AbsoluteTimeout.Duration())
		test.EqOp(t, sessions.DefaultIdleTimeout, pointer.Dereference(cfg.IdleTimeout).Duration())
		test.EqOp(t, sessionshttp.DefaultCookieName, cfg.CookieName)
	})

	T.Run("leaves configured values alone", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{
			Provider:        ProviderDatabase,
			AbsoluteTimeout: config.Duration(time.Hour),
			IdleTimeout:     pointer.To(config.Duration(time.Minute)),
			CookieName:      "sid",
			SweepInterval:   pointer.To(config.Duration(time.Second)),
		}
		cfg.EnsureDefaults()

		test.EqOp(t, ProviderDatabase, cfg.Provider)
		test.EqOp(t, time.Hour, cfg.AbsoluteTimeout.Duration())
		test.EqOp(t, time.Minute, pointer.Dereference(cfg.IdleTimeout).Duration())
		test.EqOp(t, "sid", cfg.CookieName)
		test.EqOp(t, time.Second, pointer.Dereference(cfg.SweepInterval).Duration())
	})

	// A cache reclaims its own entries, so defaulting a sweep interval for it
	// would configure a component that does not exist.
	T.Run("defaults a sweep interval only for the database provider", func(t *testing.T) {
		t.Parallel()

		cacheCfg := &Config{Provider: ProviderCache}
		cacheCfg.EnsureDefaults()
		test.Nil(t, cacheCfg.SweepInterval)

		dbCfg := &Config{Provider: ProviderDatabase}
		dbCfg.EnsureDefaults()
		test.EqOp(t, DefaultSweepInterval, pointer.Dereference(dbCfg.SweepInterval).Duration())
	})

	// Nil is the default and a spelled zero is the off-switch, which is only
	// true while this method can tell them apart. Defaulting the zero would put
	// the off-switch back out of reach.
	T.Run("leaves a spelled zero alone", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{Provider: ProviderDatabase, SweepInterval: pointer.To(config.Duration(0))}
		cfg.EnsureDefaults()

		test.EqOp(t, time.Duration(0), pointer.Dereference(cfg.SweepInterval).Duration())
	})

	// The same distinction, for the timeout whose zero means "no idle deadline
	// at all" rather than "nobody said".
	T.Run("leaves a spelled zero idle timeout alone", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{IdleTimeout: pointer.To(config.Duration(0))}
		cfg.EnsureDefaults()

		test.EqOp(t, time.Duration(0), pointer.Dereference(cfg.IdleTimeout).Duration())
	})

	// TouchInterval is the one field this method leaves alone either way: the
	// store picks it against whatever idle window it ends up with.
	T.Run("defaults no touch interval at all", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{}
		cfg.EnsureDefaults()

		test.Nil(t, cfg.TouchInterval)
	})
}

func TestConfig_ValidateWithContext(T *testing.T) {
	T.Parallel()

	T.Run("accepts a well-formed cache configuration", func(t *testing.T) {
		t.Parallel()

		must.NoError(t, memoryConfig().ValidateWithContext(t.Context()))
	})

	T.Run("rejects a provider it does not implement", func(t *testing.T) {
		t.Parallel()

		cfg := memoryConfig()
		cfg.Provider = "etcd"

		must.Error(t, cfg.ValidateWithContext(t.Context()))
	})

	// `env:",init"` leaves every sub-config populated, so validating the one
	// that was not selected would make a perfectly good configuration
	// unloadable.
	T.Run("skips the sub-config of the provider that was not selected", func(t *testing.T) {
		t.Parallel()

		// A cache config that could not build, under the database provider.
		cfg := &Config{
			Provider: ProviderDatabase,
			Cache:    cachecfg.Config{Provider: "nonsense"},
		}

		must.NoError(t, cfg.ValidateWithContext(t.Context()))
	})

	T.Run("rejects a table prefix the schema cannot render", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{
			Provider: ProviderDatabase,
			Database: sessionsdatabase.Config{TablePrefix: "trailing_"},
		}

		must.Error(t, cfg.ValidateWithContext(t.Context()))
	})

	T.Run("rejects negative timeouts", func(t *testing.T) {
		t.Parallel()

		cfg := memoryConfig()
		cfg.IdleTimeout = pointer.To(config.Duration(-time.Minute))

		must.Error(t, cfg.ValidateWithContext(t.Context()))
	})

	T.Run("accepts the off-switch by rule rather than by omission", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{Provider: ProviderDatabase, SweepInterval: pointer.To(config.Duration(0))}
		cfg.EnsureDefaults()

		must.NoError(t, cfg.ValidateWithContext(t.Context()))
	})

	// Below zero there is no cadence to configure — every negative duration
	// reaches the backend as "start nothing" — so a magnitude is somebody
	// describing a sweep they will not get.
	T.Run("rejects a negative interval", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{Provider: ProviderDatabase, SweepInterval: pointer.To(config.Duration(-30 * time.Minute))}
		cfg.EnsureDefaults()

		must.Error(t, cfg.ValidateWithContext(t.Context()))
	})
}

// TestConfig_SweepInterval exercises the field's documented contract where it
// is actually decided. The store's own WithSweeper has always honored a
// non-positive interval; what could not reach it was a configured one, because
// EnsureDefaults mapped every zero to the default before the option was built.
func TestConfig_SweepInterval(T *testing.T) {
	T.Parallel()

	// The wall clock is deliberate: inside a synctest bubble clock.NewClock
	// reads the bubble's time, so the sweeper's ticker advances with
	// time.Sleep and the store needs no test double.
	T.Run("a zero interval leaves dead rows for somebody else to remove", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			client := newTestClient(t, "")

			store, err := NewStore[principal](t.Context(), &Config{
				Provider:        ProviderDatabase,
				AbsoluteTimeout: config.Duration(time.Minute),
				IdleTimeout:     pointer.To(config.Duration(time.Minute)),
				SweepInterval:   pointer.To(config.Duration(0)),
			}, client)
			must.NoError(t, err)

			_, err = store.New(t.Context(), &principal{UserID: "u_1"})
			must.NoError(t, err)

			// Well past the row's deadline — which is the session's plus
			// Policy.Grace, since the store keeps an expired record around
			// long enough to tell a signed-out user why — and past every tick
			// a defaulted interval would have taken.
			time.Sleep(3 * time.Hour)
			synctest.Wait()

			// Still there, waiting for the scheduled Sweep this deployment runs
			// instead. While EnsureDefaults could not tell a zero from an
			// unset field the row was gone by now, and the configuration
			// said it would not be.
			test.EqOp(t, 1, sessionRowCount(t, client))
		})
	})

	T.Run("an unset interval sweeps, because a table nobody sweeps only grows", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			client := newTestClient(t, "")

			store, err := NewStore[principal](t.Context(), &Config{
				Provider:        ProviderDatabase,
				AbsoluteTimeout: config.Duration(time.Minute),
				IdleTimeout:     pointer.To(config.Duration(time.Minute)),
			}, client)
			must.NoError(t, err)

			_, err = store.New(t.Context(), &principal{UserID: "u_1"})
			must.NoError(t, err)

			time.Sleep(3 * time.Hour)
			synctest.Wait()

			test.EqOp(t, 0, sessionRowCount(t, client))
		})
	})
}

// TestConfig_IdleTimeout exercises the field's documented contract where it is
// actually decided. The store's own WithIdleTimeout has always read a
// non-positive value as "disabled"; what could not reach it was a configured
// one, because EnsureDefaults mapped every zero to the default before the
// option was built.
func TestConfig_IdleTimeout(T *testing.T) {
	T.Parallel()

	T.Run("a zero idle timeout leaves the absolute deadline as the only one", func(t *testing.T) {
		t.Parallel()

		c := newStubClock()

		cfg := memoryConfig()
		cfg.AbsoluteTimeout = config.Duration(24 * time.Hour)
		cfg.IdleTimeout = pointer.To(config.Duration(0))

		store, err := NewStore[principal](t.Context(), cfg, nil,
			WithStoreOptions(sessions.WithClock(c)))
		must.NoError(t, err)

		test.EqOp(t, time.Duration(0), store.Policy().Idle)

		session, err := store.New(t.Context(), &principal{UserID: "u_1"})
		must.NoError(t, err)

		// Well past the default idle window, and inside the absolute one. While
		// EnsureDefaults could not tell a zero from an unset field, this read
		// was sessions.ErrIdleTimeout, and the configuration said it would not
		// be.
		c.advance(2 * time.Hour)

		read, err := store.Get(t.Context(), session.ID)
		must.NoError(t, err)
		test.EqOp(t, session.CreatedAt.Add(24*time.Hour), read.ExpiresAt)
	})

	T.Run("an unset idle timeout expires a session nobody reads", func(t *testing.T) {
		t.Parallel()

		c := newStubClock()

		cfg := memoryConfig()
		cfg.AbsoluteTimeout = config.Duration(24 * time.Hour)

		store, err := NewStore[principal](t.Context(), cfg, nil,
			WithStoreOptions(sessions.WithClock(c)))
		must.NoError(t, err)

		test.EqOp(t, sessions.DefaultIdleTimeout, store.Policy().Idle)

		session, err := store.New(t.Context(), &principal{UserID: "u_1"})
		must.NoError(t, err)

		c.advance(2 * time.Hour)

		_, err = store.Get(t.Context(), session.ID)
		test.ErrorIs(t, err, sessions.ErrIdleTimeout)
	})
}

// TestConfig_TouchInterval exercises the other half of the same problem. The
// store has always read a zero interval as "refresh on every read"; what could
// not reach it was a configured one, because the option was applied only when
// the field was positive and a zero is what an unset field looked like.
func TestConfig_TouchInterval(T *testing.T) {
	T.Parallel()

	T.Run("a zero interval refreshes the idle deadline on every read", func(t *testing.T) {
		t.Parallel()

		c := newStubClock()

		cfg := memoryConfig()
		cfg.IdleTimeout = pointer.To(config.Duration(30 * time.Minute))
		cfg.TouchInterval = pointer.To(config.Duration(0))

		store, err := NewStore[principal](t.Context(), cfg, nil,
			WithStoreOptions(sessions.WithClock(c)))
		must.NoError(t, err)

		test.EqOp(t, time.Duration(0), store.Policy().Touch)

		session, err := store.New(t.Context(), &principal{UserID: "u_1"})
		must.NoError(t, err)

		// A second is inside the store's own default interval and outside
		// this one, which is the whole distinction: the read moves the
		// anchor rather than leaving it where New put it.
		c.advance(time.Second)

		read, err := store.Get(t.Context(), session.ID)
		must.NoError(t, err)
		test.EqOp(t, session.LastSeenAt.Add(time.Second), read.LastSeenAt)
	})

	// The contrast, and the reason the field is a pointer rather than a
	// documented zero: unset has to keep meaning the store's own interval.
	T.Run("an unset interval leaves the store's default in place", func(t *testing.T) {
		t.Parallel()

		c := newStubClock()

		cfg := memoryConfig()
		cfg.IdleTimeout = pointer.To(config.Duration(30 * time.Minute))

		store, err := NewStore[principal](t.Context(), cfg, nil,
			WithStoreOptions(sessions.WithClock(c)))
		must.NoError(t, err)

		test.EqOp(t, sessions.DefaultTouchInterval, store.Policy().Touch)

		session, err := store.New(t.Context(), &principal{UserID: "u_1"})
		must.NoError(t, err)

		c.advance(time.Second)

		read, err := store.Get(t.Context(), session.ID)
		must.NoError(t, err)
		test.EqOp(t, session.LastSeenAt, read.LastSeenAt)
	})

	// The store clamps its own default down to fit a short idle window, and
	// rejects an explicit interval that does not. Defaulting the field into the
	// Config would have turned the first case into the second.
	T.Run("an unset interval is clamped rather than rejected by a short idle window", func(t *testing.T) {
		t.Parallel()

		cfg := memoryConfig()
		cfg.IdleTimeout = pointer.To(config.Duration(30 * time.Second))

		store, err := NewStore[principal](t.Context(), cfg, nil)
		must.NoError(t, err)

		test.EqOp(t, 15*time.Second, store.Policy().Touch)
	})
}

// stubClock is a clock.Clock whose time moves only when a test says so.
//
// It is built on the generated mock so that a method nothing here calls panics
// rather than answering something plausible: the sessions store reads Now and
// Since and nothing else, and a store that started sleeping or ticking should
// fail this suite rather than pass it on a wall clock.
type stubClock struct {
	*clockmock.ClockMock

	now time.Time
	mu  sync.Mutex
}

var _ clock.Clock = (*stubClock)(nil)

func newStubClock() *stubClock {
	c := &stubClock{now: time.Date(2026, time.September, 13, 12, 0, 0, 0, time.UTC)}

	c.ClockMock = &clockmock.ClockMock{
		NowFunc:   c.read,
		SinceFunc: func(t time.Time) time.Duration { return c.read().Sub(t) },
	}

	return c
}

func (c *stubClock) read() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *stubClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

// sessionRowCount reads the session table directly, because a Store read
// refuses an expired session whether or not the row is still there — and
// whether the row is still there is the whole question.
func sessionRowCount(t *testing.T, client database.Client) int {
	t.Helper()

	var count int
	must.NoError(t, client.Reader().QueryRowContext(t.Context(), "SELECT COUNT(*) FROM sessions").Scan(&count))

	return count
}

func TestNewStore(T *testing.T) {
	T.Parallel()

	T.Run("requires a config", func(t *testing.T) {
		t.Parallel()

		_, err := NewStore[principal](t.Context(), nil, nil)
		test.ErrorIs(t, err, errors.ErrNilInputParameter)
	})

	T.Run("builds a working cache-backed store with no database client", func(t *testing.T) {
		t.Parallel()

		store, err := NewStore[principal](t.Context(), memoryConfig(), nil)
		must.NoError(t, err)

		session, err := store.New(t.Context(), &principal{UserID: "u_1"})
		must.NoError(t, err)

		read, err := store.Get(t.Context(), session.ID)
		must.NoError(t, err)
		test.EqOp(t, "u_1", read.Data.UserID)
	})

	T.Run("builds a working database-backed store", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{Provider: ProviderDatabase}

		store, err := NewStore[principal](t.Context(), cfg, newTestClient(t, ""))
		must.NoError(t, err)

		session, err := store.New(t.Context(), &principal{UserID: "u_1"})
		must.NoError(t, err)

		read, err := store.Get(t.Context(), session.ID)
		must.NoError(t, err)
		test.EqOp(t, "u_1", read.Data.UserID)
	})

	// newBackend is the narrowing seam: sessions/database.NewBackend returns its
	// own *Backend[T], and returning that straight through made a nil pointer a
	// non-nil sessions.Backend[T] on every one of its six failure paths.
	// Exercised through newBackend rather than NewStore because NewStore checks
	// the error and discards the value, so the trap is invisible from outside.
	T.Run("a failed database backend is a nil interface, not a typed nil", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{Provider: ProviderDatabase}
		cfg.EnsureDefaults()

		backend, err := newBackend[principal](t.Context(), cfg, nil, newOptions(nil))
		test.ErrorIs(t, err, sessionsdatabase.ErrNilClient)

		// Compared against nil directly rather than with test.Nil, which is
		// satisfied by a nil pointer inside a non-nil interface — the exact
		// value this asserts is absent.
		test.True(t, backend == nil)
	})

	// An unrecognized provider must not fall back to something that works in
	// development and signs everybody out in production.
	T.Run("refuses a provider it does not implement", func(t *testing.T) {
		t.Parallel()

		cfg := memoryConfig()
		cfg.Provider = "etcd"

		_, err := NewStore[principal](t.Context(), cfg, nil)
		must.Error(t, err)
	})

	T.Run("applies the configured timeouts to the store", func(t *testing.T) {
		t.Parallel()

		cfg := memoryConfig()
		cfg.AbsoluteTimeout = config.Duration(2 * time.Hour)
		cfg.IdleTimeout = pointer.To(config.Duration(20 * time.Minute))
		cfg.TouchInterval = pointer.To(config.Duration(30 * time.Second))

		store, err := NewStore[principal](t.Context(), cfg, nil)
		must.NoError(t, err)

		policy := store.Policy()
		test.EqOp(t, 2*time.Hour, policy.Absolute)
		test.EqOp(t, 20*time.Minute, policy.Idle)
		test.EqOp(t, 30*time.Second, policy.Touch)
	})

	// Zero is a meaningful touch interval — refresh on every read — but it is
	// also what an unset field looks like, so the option is only applied when
	// the field says something.
	T.Run("leaves the store's default touch interval alone when unconfigured", func(t *testing.T) {
		t.Parallel()

		store, err := NewStore[principal](t.Context(), memoryConfig(), nil)
		must.NoError(t, err)

		test.EqOp(t, sessions.DefaultTouchInterval, store.Policy().Touch)
	})

	// The pass-through slot: caller options are applied last, so they win over
	// anything the Config derived.
	T.Run("caller options win over the config", func(t *testing.T) {
		t.Parallel()

		cfg := memoryConfig()
		cfg.IdleTimeout = pointer.To(config.Duration(20 * time.Minute))

		store, err := NewStore[principal](t.Context(), cfg, nil,
			WithStoreOptions(sessions.WithIdleTimeout(5*time.Minute)))
		must.NoError(t, err)

		test.EqOp(t, 5*time.Minute, store.Policy().Idle)
	})

	T.Run("validates before it builds", func(t *testing.T) {
		t.Parallel()

		cfg := memoryConfig()
		cfg.TouchInterval = pointer.To(config.Duration(-time.Second))

		_, err := NewStore[principal](t.Context(), cfg, nil)
		must.Error(t, err)
	})

	T.Run("defaults an empty config to a working cache store", func(t *testing.T) {
		t.Parallel()

		// What a service that sets no SESSIONS_ variables at all gets: the
		// memory provider, which is wrong for a fleet and right for a test, and
		// the documented timeouts.
		cfg := &Config{Cache: cachecfg.Config{Provider: cachecfg.ProviderMemory}}

		store, err := NewStore[principal](t.Context(), cfg, nil)
		must.NoError(t, err)
		test.EqOp(t, sessions.DefaultIdleTimeout, store.Policy().Idle)
	})
}

func TestNewManager(T *testing.T) {
	T.Parallel()

	T.Run("requires a config", func(t *testing.T) {
		t.Parallel()

		_, err := NewManager[principal](t.Context(), nil, nil, nil)
		test.ErrorIs(t, err, errors.ErrNilInputParameter)
	})

	T.Run("requires a cookie manager", func(t *testing.T) {
		t.Parallel()

		_, err := NewManager[principal](t.Context(), memoryConfig(), nil, nil)
		test.ErrorIs(t, err, sessionshttp.ErrNilCookieManager)
	})

	T.Run("builds a manager over the configured store", func(t *testing.T) {
		t.Parallel()

		manager, err := NewManager[principal](t.Context(), memoryConfig(), nil, newTestCookieManager(t))
		must.NoError(t, err)
		must.NotNil(t, manager)
	})

	T.Run("names the cookie from the config", func(t *testing.T) {
		t.Parallel()

		cfg := memoryConfig()
		cfg.CookieName = "sid"

		manager, err := NewManager[principal](t.Context(), cfg, nil, newTestCookieManager(t))
		must.NoError(t, err)

		res := httptest.NewRecorder()

		_, err = manager.Issue(t.Context(), res, &principal{UserID: "u_1"})
		must.NoError(t, err)

		set := res.Result().Cookies()
		must.SliceLen(t, 1, set)
		test.EqOp(t, "sid", set[0].Name)
	})
}

// newTestCookieManager builds a cookie manager with throwaway keys.
func newTestCookieManager(t *testing.T) cookies.Manager {
	t.Helper()

	cipher, err := aes.NewCipher([]byte("0123456789abcdef0123456789abcdef"))
	must.NoError(t, err)

	ring, err := encryption.NewKeyring("k1", []encryption.RingKey{{ID: "k1", Cipher: cipher}})
	must.NoError(t, err)

	manager, err := cookies.NewManager(&cookies.Config{Lifetime: config.Duration(24 * time.Hour)}, ring)
	must.NoError(t, err)

	return manager
}
