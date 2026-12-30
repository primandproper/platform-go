package grpc_test

import (
	"context"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/primandproper/platform-go/v16/audit"
	"github.com/primandproper/platform-go/v16/audit/auditpb"
	auditgrpc "github.com/primandproper/platform-go/v16/audit/grpc"
	auditclient "github.com/primandproper/platform-go/v16/audit/grpc/client"
	"github.com/primandproper/platform-go/v16/audit/migrations"
	"github.com/primandproper/platform-go/v16/errormappers"

	"github.com/primandproper/primitives-go/v3/database"
	"github.com/primandproper/primitives-go/v3/database/dialect"
	"github.com/primandproper/primitives-go/v3/database/sqlite"
	platformerrors "github.com/primandproper/primitives-go/v3/errors"
	grpcerrors "github.com/primandproper/primitives-go/v3/errors/grpc"
	"github.com/primandproper/primitives-go/v3/tenancy"

	"github.com/shoenig/test/must"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"
)

// The suite runs against a real SQLite database, a real recorder writing a real
// hash chain, a real reader and a real gRPC connection on a bufconn.
//
// What these tests are for is the seams: the converters, the scope binding, and
// the error mapping that turns an entry belonging to somebody else into the same
// answer as one that was never written. A mocked reader would answer for the
// half of every one of those that is hardest to get right — in particular it
// would let a cross-scope read pass, since the mock would return whatever the
// test told it to.

// TestMain registers the domain tier's error mappers once for the binary.
//
// It is the only honest way to test them: the two registries are process-global,
// and registering inside each test would assert that appending the same mappers
// repeatedly is harmless rather than that appending them once is enough. It is
// also exactly the call a consumer owes — see the package doc — so a suite that
// omitted it would be testing a mounting nobody should perform.
func TestMain(m *testing.M) {
	errormappers.Register()
	m.Run()
}

// The two tenants the suite writes for, and the scope the resolver hands a
// request that named neither.
var (
	ours   = tenancy.Of("acct_ours")
	theirs = tenancy.Of("acct_theirs")
)

// mdScope is the metadata the suite's stand-in for a connection-borne scope
// travels in.
//
// Metadata rather than a context value, because a context value does not cross
// a connection: a real consumer's resolver reads a host, a certificate or a
// token's claim, and this is that with the lookup replaced by the answer.
const mdScope = "test-scope"

// The two values that make the resolver misbehave on purpose.
const (
	scopeUnplaceable = "unplaceable"
	scopeUnset       = "unset"
)

// asScope stamps the scope a request is against onto an outgoing context.
func asScope(ctx context.Context, scope string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, mdScope, scope)
}

// resolveScope is the consumer's half of the tenancy seam, as small as the
// signature allows: it reads the connection and knows nothing about the request.
func resolveScope(ctx context.Context) (tenancy.Scope, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return tenancy.Scope{}, errNoScopeOnConnection
	}

	values := md.Get(mdScope)
	if len(values) == 0 || values[0] == "" {
		return tenancy.Scope{}, errNoScopeOnConnection
	}

	switch values[0] {
	case scopeUnplaceable:
		return tenancy.Scope{}, errNoScopeOnConnection
	case scopeUnset:
		// A resolver that answers without an error and without a scope, which
		// is the mistake the server validates against rather than trusting.
		return tenancy.Scope{}, nil
	default:
		return tenancy.Of(values[0]), nil
	}
}

// errNoScopeOnConnection is what a resolver returns for a request it cannot
// place. It is a test's error rather than one of this module's: what carries
// the scope is the consumer's, and so is the failure to find it.
var errNoScopeOnConnection = platformerrors.New("no scope on the connection")

// testClientConfig is the minimum database.ClientConfig a SQLite client needs.
type testClientConfig struct {
	connectionString string
}

var _ database.ClientConfig = (*testClientConfig)(nil)

func (c *testClientConfig) GetReadConnectionString() string   { return c.connectionString }
func (c *testClientConfig) GetWriteConnectionString() string  { return c.connectionString }
func (c *testClientConfig) GetMaxPingAttempts() uint64        { return 1 }
func (c *testClientConfig) GetPingWaitPeriod() time.Duration  { return time.Millisecond }
func (c *testClientConfig) GetMaxIdleConns() int              { return 2 }
func (c *testClientConfig) GetMaxOpenConns() int              { return 1 }
func (c *testClientConfig) GetConnMaxLifetime() time.Duration { return time.Minute }
func (c *testClientConfig) GetLogQueries() bool               { return false }

// harness is one database, one reader and one connected client.
type harness struct {
	db     database.Client
	reader *audit.SQLReader
	client *auditclient.Client
	admin  auditpb.AuditAdministrationServiceClient

	// rootCtx carries no scope. Every request context is built from it rather
	// than from the last one, because metadata appends: a context derived from
	// one that already names a scope ends up naming two.
	rootCtx context.Context

	// mine and yours are one entry in each tenant's log, recorded in that
	// order, so every test has an id it may read and an id it may not.
	mine  *audit.Entry
	yours *audit.Entry
}

// newDatabase is an empty SQLite client, for the constructor tests that need a
// database.Client and never run a statement through it.
func newDatabase(t *testing.T) database.Client {
	t.Helper()

	db, err := sqlite.NewDatabaseClient(t.Context(),
		&testClientConfig{connectionString: filepath.Join(t.TempDir(), "audit.db")})
	must.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	return db
}

// newHarness stands the whole stack up and records one entry per tenant.
func newHarness(t *testing.T, opts ...auditgrpc.Option) *harness {
	t.Helper()

	db := newDatabase(t)

	stmts, err := migrations.Statements(dialect.SQLite, audit.DefaultTablePrefix)
	must.NoError(t, err)

	for _, stmt := range stmts {
		_, execErr := db.Writer().ExecContext(t.Context(), stmt)
		must.NoError(t, execErr)
	}

	recorder, err := audit.NewRecorder(dialect.SQLite)
	must.NoError(t, err)

	reader, err := audit.NewReader(db.Dialect())
	must.NoError(t, err)

	// The harness's resolver goes first so a caller's opts can replace it.
	srv, err := auditgrpc.NewServer(reader, db,
		append([]auditgrpc.Option{auditgrpc.WithScopeResolver(resolveScope)}, opts...)...)
	must.NoError(t, err)

	// The error-encoding interceptor is what puts a sentinel into the status
	// details, and the client's decoding one is what takes it out again.
	// Without both, every errors.Is below would fail against a *status.Error.
	grpcServer := grpc.NewServer(grpc.ChainUnaryInterceptor(grpcerrors.UnaryErrorEncodingInterceptor(grpcerrors.WithPeerDetail())))
	srv.RegisterOn(grpcServer)

	listener := bufconn.Listen(1 << 20)

	go func() { _ = grpcServer.Serve(listener) }()

	t.Cleanup(grpcServer.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		auditclient.DefaultInterceptors(),
	)
	must.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	h := &harness{
		db:      db,
		reader:  reader,
		client:  auditclient.Wrap(conn),
		admin:   auditpb.NewAuditAdministrationServiceClient(conn),
		rootCtx: t.Context(),
		mine:    entryFor(ours, "article_1"),
		yours:   entryFor(theirs, "article_2"),
	}

	// Two tenants, two calls: a recording names the chain it appends to, so the
	// second tenant's entry is a second write rather than another element of
	// the first one's slice.
	must.NoError(t, db.WithTransaction(t.Context(), func(tx database.Tx) error {
		if recordErr := recorder.Record(t.Context(), tx, ours, h.mine); recordErr != nil {
			return recordErr
		}

		return recorder.Record(t.Context(), tx, theirs, h.yours)
	}))

	return h
}

// record writes one more entry into one tenant's chain, for the tests that need
// a second one.
func (h *harness) record(t *testing.T, scope tenancy.Scope, entries ...*audit.Entry) {
	t.Helper()

	recorder, err := audit.NewRecorder(dialect.SQLite)
	must.NoError(t, err)

	must.NoError(t, h.db.WithTransaction(t.Context(), func(tx database.Tx) error {
		return recorder.Record(t.Context(), tx, scope, entries...)
	}))
}

// asOurs is a request context carrying the tenant every read below is entitled
// to, and asTheirs one carrying the other.
func (h *harness) asOurs() context.Context   { return asScope(h.rootCtx, ours.Owner()) }
func (h *harness) asTheirs() context.Context { return asScope(h.rootCtx, theirs.Owner()) }

// entryFor builds a minimally valid entry for a scope.
func entryFor(scope tenancy.Scope, resourceID string) *audit.Entry {
	return &audit.Entry{
		EventType:    audit.EventUpdated,
		ResourceType: "article",
		ResourceID:   resourceID,
		Scope:        scope,
		Actor:        audit.Actor{ID: "user_1", Type: audit.ActorUser, IP: "203.0.113.7"},
		Changes:      map[string]audit.Change{"name": {Old: "Draft", New: "Final"}},
		Metadata:     map[string]string{"reason": "a typo"},
	}
}
