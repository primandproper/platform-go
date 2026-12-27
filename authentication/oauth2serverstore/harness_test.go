package oauth2serverstore

import (
	stderrors "errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/primandproper/platform-go/v15/authentication/oauth2serverstore/migrations"

	"github.com/primandproper/primitives-go/v3/authentication/oauth2server"
	"github.com/primandproper/primitives-go/v3/clock"
	clockmock "github.com/primandproper/primitives-go/v3/clock/mock"
	"github.com/primandproper/primitives-go/v3/database"
	"github.com/primandproper/primitives-go/v3/database/dialect"
	"github.com/primandproper/primitives-go/v3/database/sqlite"
	loggingnoop "github.com/primandproper/primitives-go/v3/observability/logging/noop"
	tracingnoop "github.com/primandproper/primitives-go/v3/observability/tracing/noop"

	"github.com/shoenig/test/must"
)

// testClientConfig is the minimum database.ClientConfig a client needs.
type testClientConfig struct {
	connectionString string

	// maxOpenConns is zero for SQLite, which serializes on the file anyway, and
	// set for the container runs — where the cases about two requests racing for
	// one credential need two connections to race on.
	maxOpenConns int
}

var _ database.ClientConfig = (*testClientConfig)(nil)

func (c *testClientConfig) GetReadConnectionString() string  { return c.connectionString }
func (c *testClientConfig) GetWriteConnectionString() string { return c.connectionString }

func (c *testClientConfig) GetMaxPingAttempts() uint64       { return 30 }
func (c *testClientConfig) GetPingWaitPeriod() time.Duration { return time.Second }
func (c *testClientConfig) GetMaxIdleConns() int             { return 2 }

func (c *testClientConfig) GetMaxOpenConns() int {
	if c.maxOpenConns > 0 {
		return c.maxOpenConns
	}

	return 1
}

func (c *testClientConfig) GetConnMaxLifetime() time.Duration { return time.Minute }
func (c *testClientConfig) GetLogQueries() bool               { return false }

// newTestClient builds a SQLite-backed client with this package's five tables
// created.
//
// SQLite exercises the real SQL — the placeholder rendering, the insert-ignore
// clause, the guarded UPDATE that makes a credential single-use, the
// transaction a family revocation runs in — without a container, so the store's
// core behavior is covered by `make test` rather than only by integration runs.
func newTestClient(t *testing.T) database.Client {
	t.Helper()

	client, err := sqlite.NewDatabaseClient(t.Context(),
		&testClientConfig{connectionString: filepath.Join(t.TempDir(), "oauth2.db")})
	must.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	createTables(t, client, dialect.SQLite, DefaultTablePrefix)

	return client
}

// createTables runs the shipped DDL against a client.
func createTables(t *testing.T, client database.Client, d dialect.Dialect, prefix string) {
	t.Helper()

	stmts, err := migrations.Statements(d, prefix)
	must.NoError(t, err)
	must.SliceNotEmpty(t, stmts)

	for _, stmt := range stmts {
		_, execErr := client.Writer().ExecContext(t.Context(), stmt)
		must.NoError(t, execErr)
	}
}

// newTestStore builds a store over a fresh SQLite database.
func newTestStore(t *testing.T, opts ...Option) *Store {
	t.Helper()

	store, err := NewStore(&Config{}, newTestClient(t), append([]Option{
		WithLogger(loggingnoop.NewLogger()),
		WithTracerProvider(tracingnoop.NewTracerProvider()),
	}, opts...)...)
	must.NoError(t, err)

	return store
}

// stoppedAt is a Clock that always reads at.
//
// Sweep takes no horizon, so this is how a test says "sweep as of then": build
// the store against a clock stopped there. Only Now is set, which is every
// method a store without a sweeper reaches.
func stoppedAt(at time.Time) clock.Clock {
	return &clockmock.ClockMock{NowFunc: func() time.Time { return at }}
}

// storeAccessToken and storeRefreshToken write one token's row directly. The
// store writes tokens only as the pair an exchange issued, and what these tests
// are about is what it does with a row once it is there.
func storeAccessToken(t *testing.T, store *Store, token *oauth2server.AccessToken) {
	t.Helper()

	stored, err := store.q.CreateAccessToken(t.Context(), store.db.Writer(), createAccessTokenParams(token))
	must.NoError(t, err)
	must.EqOp(t, int64(1), stored)
}

func storeRefreshToken(t *testing.T, store *Store, token *oauth2server.RefreshToken) {
	t.Helper()

	stored, err := store.q.CreateRefreshToken(t.Context(), store.db.Writer(), createRefreshTokenParams(token))
	must.NoError(t, err)
	must.EqOp(t, int64(1), stored)
}

// registerClient records a registration if it is not there, because an access
// token reads as expired once its client is gone.
func registerClient(t *testing.T, store *Store, clientID string) {
	t.Helper()

	err := store.CreateClient(t.Context(), &oauth2server.Client{CreatedAt: time.Now().UTC(), ID: clientID})
	if !stderrors.Is(err, oauth2server.ErrClientExists) {
		must.NoError(t, err)
	}
}

// issuePair is an issue function minting one live pair whose hashes and family are
// derived from name.
func issuePair(
	name string,
) func(*oauth2server.AuthorizationCode) (*oauth2server.AccessToken, *oauth2server.RefreshToken, error) {
	return func(*oauth2server.AuthorizationCode) (*oauth2server.AccessToken, *oauth2server.RefreshToken, error) {
		now := time.Now().UTC().Truncate(time.Microsecond)

		return &oauth2server.AccessToken{
			IssuedAt: now, ExpiresAt: now.Add(time.Hour),
			Hash: oauth2server.Hash("issued_access_" + name), ClientID: "x", FamilyID: "issued_" + name,
		}, &oauth2server.RefreshToken{
			IssuedAt: now, ExpiresAt: now.Add(time.Hour),
			Hash: oauth2server.Hash("issued_refresh_" + name), ClientID: "x", FamilyID: "issued_" + name,
		}, nil
	}
}

// issueNothing is an issue function a test expects never to be reached.
func issueNothing[T any](*T) (*oauth2server.AccessToken, *oauth2server.RefreshToken, error) {
	return nil, nil, stderrors.New("the issue function was called")
}
