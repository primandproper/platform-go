package audit

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/primandproper/primitives-go/v3/database"
	"github.com/primandproper/primitives-go/v3/database/dialect"
	platformerrors "github.com/primandproper/primitives-go/v3/errors"
	"github.com/primandproper/primitives-go/v3/filtering"
	"github.com/primandproper/primitives-go/v3/tenancy"

	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
)

// errDatabase is what the fault-injecting client returns from every statement.
var errDatabase = platformerrors.New("database is on fire")

// failingClient is a database.Client whose every statement fails.
//
// These branches are otherwise unreachable — a real database does not fail on
// demand — and they are the ones that decide whether a failure surfaces to the
// caller or is quietly swallowed. Swallowing one here is the worst thing this
// package can do: a Record that reports success without writing leaves a
// committed change with no record of who made it, which is precisely the state
// the package exists to make impossible.
type failingClient struct {
	closed *sql.DB
}

var _ database.Client = (*failingClient)(nil)

func (c *failingClient) Reader() database.SQLQueryExecutor { return &failingExecutor{closed: c.closed} }
func (c *failingClient) Writer() database.SQLQueryExecutor { return &failingExecutor{closed: c.closed} }
func (*failingClient) Dialect() dialect.Dialect            { return dialect.SQLite }
func (*failingClient) Close() error                        { return nil }
func (*failingClient) CurrentTime() time.Time              { return time.Time{} }

// WithTransaction invokes fn with a failing executor and returns whatever fn
// reports, mirroring the real client: the callback runs, its statements fail,
// and the error propagates out through the rollback.
func (c *failingClient) WithTransaction(_ context.Context, fn func(database.Tx) error, _ ...database.TxOption) error {
	return fn(database.NewTxForTesting(&failingExecutor{closed: c.closed}))
}

type failingExecutor struct {
	closed *sql.DB
}

var _ database.SQLQueryExecutor = (*failingExecutor)(nil)

func (*failingExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errDatabase
}

func (*failingExecutor) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errDatabase
}

func (*failingExecutor) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, errDatabase
}

// QueryRowContext delegates to a closed *sql.DB, whose Row reports "database is
// closed" on Scan.
//
// A zero-value &sql.Row{} is not usable here: it has no underlying rows and
// panics rather than reporting an error, so the only way to obtain a Row
// carrying a failure is to ask a real pool that cannot serve it.
func (e *failingExecutor) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return e.closed.QueryRowContext(ctx, query, args...)
}

// newFailingClient builds a client whose statements all fail. The closed pool
// exists only to source *sql.Row values that report an error.
func newFailingClient(t *testing.T) *failingClient {
	t.Helper()

	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "closed.db"))
	must.NoError(t, err)
	must.NoError(t, db.Close())

	return &failingClient{closed: db}
}

func TestRecorder_PropagatesFailures(T *testing.T) {
	T.Parallel()

	T.Run("reports a chain head that cannot be read", func(t *testing.T) {
		t.Parallel()

		client := newFailingClient(t)
		r := newTestRecorder(t, newStubClock())

		err := client.WithTransaction(t.Context(), func(q database.Tx) error {
			return r.Record(t.Context(), q, tenancy.Of("acct_1"), entryFor(tenancy.Of("acct_1"), "article_1"))
		})
		test.Error(t, err)
	})

	T.Run("reports an insert that fails", func(t *testing.T) {
		t.Parallel()

		// The chain row read succeeds against a real database; the entry insert
		// is what fails, via an executor that only breaks on Exec.
		client := newTestClient(t)
		r := newTestRecorder(t, newStubClock())

		must.NoError(t, client.WithTransaction(t.Context(), func(q database.Tx) error {
			return r.Record(t.Context(), q, tenancy.Of("acct_1"), entryFor(tenancy.Of("acct_1"), "seed"))
		}))

		err := client.WithTransaction(t.Context(), func(q database.Tx) error {
			return r.Record(t.Context(), database.NewTxForTesting(&execFailingExecutor{SQLQueryExecutor: q}), tenancy.Of("acct_1"), entryFor(tenancy.Of("acct_1"), "article_1"))
		})
		test.ErrorIs(t, err, errDatabase)
	})

	T.Run("reports a value that cannot be encoded", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)
		r := newTestRecorder(t, newStubClock())

		entry := entryFor(tenancy.Of("acct_1"), "article_1")
		// A channel has no JSON encoding, so the canonical form cannot be built
		// — and an entry whose digest cannot be computed must not be written.
		entry.Changes = map[string]Change{"broken": {New: make(chan int)}}

		err := client.WithTransaction(t.Context(), func(q database.Tx) error {
			return r.Record(t.Context(), q, tenancy.Of("acct_1"), entry)
		})
		test.Error(t, err)

		test.EqOp(t, 0, countRows(t, client, "audit_log_entries", "1=1"))
	})

	T.Run("reports a value that cannot be hashed for redaction", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)
		r := newTestRecorder(t, newStubClock(),
			WithRedaction("article", Redaction{Hash: []string{"old", "new", "meta"}}))

		for _, changes := range []map[string]Change{
			{"old": {Old: make(chan int)}},
			{"new": {New: make(chan int)}},
		} {
			entry := entryFor(tenancy.Of("acct_1"), "article_1")
			entry.Changes = changes

			err := client.WithTransaction(t.Context(), func(q database.Tx) error {
				return r.Record(t.Context(), q, tenancy.Of("acct_1"), entry)
			})
			test.Error(t, err)
		}
	})
}

// execFailingExecutor passes reads through to a working executor and fails
// every write, so the statement under test is the insert rather than the chain
// read that precedes it.
type execFailingExecutor struct {
	database.SQLQueryExecutor
}

func (*execFailingExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errDatabase
}

func TestReader_PropagatesFailures(T *testing.T) {
	T.Parallel()

	// The reader and the executor come from the same closed client: the reader
	// is built over it for its dialect, and the executor it is handed is the one
	// whose statements fail.
	newFailingReader := func(t *testing.T) (Reader, database.SQLQueryExecutor) {
		t.Helper()

		client := newFailingClient(t)

		r, err := NewReader(client.Dialect())
		must.NoError(t, err)

		return r, client.Reader()
	}

	T.Run("Get", func(t *testing.T) {
		t.Parallel()

		reader, q := newFailingReader(t)

		_, err := reader.GetAcrossScopes(t.Context(), q, "entry_1")
		test.Error(t, err)
	})

	T.Run("List", func(t *testing.T) {
		t.Parallel()

		reader, q := newFailingReader(t)

		_, err := reader.ListAcrossScopes(t.Context(), q, nil, filtering.DefaultQueryFilter())
		test.ErrorIs(t, err, errDatabase)
	})

	T.Run("Verify", func(t *testing.T) {
		t.Parallel()

		reader, q := newFailingReader(t)

		_, err := reader.Verify(t.Context(), q, tenancy.Of("acct_1"), time.Time{}, time.Time{}, ChainStart)
		test.ErrorIs(t, err, errDatabase)
	})

	T.Run("Verify reports a chain row that cannot be read", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)
		recorder := newTestRecorder(t, newStubClock())
		record(t, client, recorder, entryFor(tenancy.Of("acct_1"), "article_1"))

		// The chain row is gone but its table is not, so the read fails rather
		// than reporting no rows — the case where "never pruned" cannot be
		// assumed.
		exec(t, client, "DROP TABLE "+"audit_log_chains")

		_, err := newTestReader(t, client).Verify(t.Context(), client.Reader(), tenancy.Of("acct_1"), time.Time{}, time.Time{}, ChainStart)
		test.Error(t, err)
	})

	T.Run("Verify reports an anchor lookup that fails", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)
		c := newStubClock()
		recorder := newTestRecorder(t, c)

		record(t, client, recorder, entryFor(tenancy.Of("acct_1"), "r1"))

		// Recorded a day later, so the window below genuinely excludes the first
		// entry and the walk has to go fetch it to anchor against.
		c.advance(24 * time.Hour)

		second := entryFor(tenancy.Of("acct_1"), "r2")
		record(t, client, recorder, second)

		// A range starting mid-chain has to fetch the entry before it; that read
		// failing is not the same as the entry being absent, and must not be
		// reported as tampering.
		// One read — the chain row — goes through; the anchor lookup after it
		// does not.
		remaining := 1

		reader, err := NewReader(client.Dialect())
		must.NoError(t, err)

		_, err = reader.Verify(t.Context(),
			&rowFailingExecutor{SQLQueryExecutor: client.Reader(), remaining: &remaining},
			tenancy.Of("acct_1"), second.RecordedAt.Add(-time.Second), time.Time{}, ChainStart)
		test.Error(t, err)
	})
}

// rowFailingExecutor serves the first `remaining` single-row reads normally and
// breaks every one after that.
//
// It is handed straight to the read under test, which is what makes the counter
// mean anything: one Verify runs every one of its statements on the executor it
// was given, so state kept here survives from the chain read to the anchor
// lookup after it. It used to have to wrap a database.Client for that, because
// a reader that called Reader() per statement reset any per-executor state
// before it reached zero.
type rowFailingExecutor struct {
	database.SQLQueryExecutor
	remaining *int
}

func (e *rowFailingExecutor) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	if *e.remaining > 0 {
		*e.remaining--

		return e.SQLQueryExecutor.QueryRowContext(ctx, query, args...)
	}

	return e.SQLQueryExecutor.QueryRowContext(ctx, "SELECT nonexistent_column", args...)
}

func TestRows_ReportUndecodableBlobs(T *testing.T) {
	T.Parallel()

	T.Run("surfaces a row that cannot be scanned into an entry", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)
		recorder := newTestRecorder(t, newStubClock())
		entry := entryFor(tenancy.Of("acct_1"), "article_1")
		record(t, client, recorder, entry)

		// Field blobs that are not JSON: a decode failure has to be reported
		// rather than yielding an entry with silently empty changes.
		exec(t, client,
			"UPDATE audit_log_entries SET change_set = ? WHERE id = ?", []byte("not json"), entry.ID)

		_, err := newTestReader(t, client).GetAcrossScopes(t.Context(), client.Reader(), entry.ID)
		test.Error(t, err)

		exec(t, client,
			"UPDATE audit_log_entries SET change_set = NULL, metadata = ? WHERE id = ?",
			[]byte("not json"), entry.ID)

		_, err = newTestReader(t, client).ListAcrossScopes(t.Context(), client.Reader(), nil, nil)
		test.Error(t, err)
	})
}
