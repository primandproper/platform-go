package retention

import (
	"context"
	"testing"
	"time"

	"github.com/primandproper/platform-go/v15/audit"

	primitivesconfig "github.com/primandproper/primitives-go/v3/config"
	"github.com/primandproper/primitives-go/v3/database"
	"github.com/primandproper/primitives-go/v3/database/dialect"
	platformerrors "github.com/primandproper/primitives-go/v3/errors"
	"github.com/primandproper/primitives-go/v3/filtering"
	"github.com/primandproper/primitives-go/v3/jobs"
	"github.com/primandproper/primitives-go/v3/tenancy"

	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
)

func TestSweeperConfig(T *testing.T) {
	T.Parallel()

	T.Run("EnsureDefaults fills every unset knob", func(t *testing.T) {
		t.Parallel()

		cfg := &SweeperConfig{}
		cfg.EnsureDefaults()

		test.EqOp(t, DefaultBatchSize, cfg.BatchSize)
		test.EqOp(t, DefaultMaxBatches, cfg.MaxBatches)
		test.EqOp(t, DefaultBacklogCeiling, cfg.BacklogCeiling)

		// Zero survives: no pause is a legitimate setting for a sweep against a
		// database nothing else is using, and defaulting it would make that
		// unexpressible.
		test.EqOp(t, time.Duration(0), cfg.BatchPause.Duration())
	})

	T.Run("EnsureDefaults keeps what was set", func(t *testing.T) {
		t.Parallel()

		cfg := &SweeperConfig{BatchSize: 7, MaxBatches: 9, BacklogCeiling: 11, BatchPause: primitivesconfig.Duration(time.Second)}
		cfg.EnsureDefaults()

		test.EqOp(t, 7, cfg.BatchSize)
		test.EqOp(t, 9, cfg.MaxBatches)
		test.EqOp(t, 11, cfg.BacklogCeiling)
		test.EqOp(t, time.Second, cfg.BatchPause.Duration())
	})

	T.Run("a negative pause is replaced rather than accepted", func(t *testing.T) {
		t.Parallel()

		cfg := &SweeperConfig{BatchPause: primitivesconfig.Duration(-time.Second)}
		cfg.EnsureDefaults()

		test.EqOp(t, DefaultBatchPause, cfg.BatchPause.Duration())
	})

	T.Run("validates the filled config", func(t *testing.T) {
		t.Parallel()

		cfg := &SweeperConfig{}
		cfg.EnsureDefaults()
		must.NoError(t, cfg.ValidateWithContext(t.Context()))
	})

	T.Run("rejects an unfilled config", func(t *testing.T) {
		t.Parallel()

		// Defaults are applied before validation everywhere in this module, so
		// this is only reachable by validating by hand — which is exactly when
		// a zero batch size should be refused rather than read as "no bound".
		test.Error(t, (&SweeperConfig{}).ValidateWithContext(t.Context()))
	})
}

func TestNewSweeper(T *testing.T) {
	T.Parallel()

	policies := []Policy{{Name: "widgets", Scope: tenancy.Global(), Target: Table{Name: widgetsTable, Column: "created_at"}, Age: time.Hour}}

	T.Run("builds from a zero config", func(t *testing.T) {
		t.Parallel()

		sweeper, err := NewSweeper(t.Context(), &SweeperConfig{}, newTestClient(t), policies)
		must.NoError(t, err)
		test.EqOp(t, DefaultBatchSize, sweeper.cfg.BatchSize)
	})

	T.Run("rejects a nil config", func(t *testing.T) {
		t.Parallel()

		_, err := NewSweeper(t.Context(), nil, newTestClient(t), policies)
		test.ErrorIs(t, err, platformerrors.ErrNilInputParameter)
	})

	T.Run("rejects a nil client", func(t *testing.T) {
		t.Parallel()

		_, err := NewSweeper(t.Context(), &SweeperConfig{}, nil, policies)
		test.ErrorIs(t, err, ErrNilDatabaseClient)
	})

	T.Run("rejects an empty policy set", func(t *testing.T) {
		t.Parallel()

		// A sweeper with nothing to sweep is indistinguishable at runtime from
		// one whose policies all work.
		_, err := NewSweeper(t.Context(), &SweeperConfig{}, newTestClient(t), nil)
		test.ErrorIs(t, err, ErrNoPolicies)
	})

	T.Run("one bad policy fails the whole construction", func(t *testing.T) {
		t.Parallel()

		_, err := NewSweeper(t.Context(), &SweeperConfig{}, newTestClient(t), []Policy{
			policies[0],
			{Name: "typo", Scope: tenancy.Global(), Target: Table{Name: "not an identifier", Column: "created_at"}},
		})
		test.ErrorIs(t, err, dialect.ErrInvalidIdentifier)
	})

	T.Run("rejects two policies sharing a name", func(t *testing.T) {
		t.Parallel()

		_, err := NewSweeper(t.Context(), &SweeperConfig{}, newTestClient(t), []Policy{policies[0], policies[0]})
		test.ErrorIs(t, err, ErrDuplicatePolicy)
	})

	T.Run("copies the caller's slice", func(t *testing.T) {
		t.Parallel()

		given := []Policy{{Name: "widgets", Scope: tenancy.Global(), Target: Table{Name: widgetsTable, Column: "created_at"}}}

		sweeper, err := NewSweeper(t.Context(), &SweeperConfig{}, newTestClient(t), given)
		must.NoError(t, err)

		given[0].Disabled = true

		test.False(t, sweeper.Policies()[0].Disabled)
	})

	T.Run("defaults are applied before the config is validated", func(t *testing.T) {
		t.Parallel()

		// A knob left unset has a documented default, so it is not a validation
		// failure — validating first would turn the common case into one.
		sweeper, err := NewSweeper(t.Context(), &SweeperConfig{BatchPause: primitivesconfig.Duration(time.Second)}, newTestClient(t), policies)
		must.NoError(t, err)
		test.EqOp(t, DefaultBacklogCeiling, sweeper.cfg.BacklogCeiling)
	})
}

func TestSweeper_Sweep(T *testing.T) {
	T.Parallel()

	T.Run("deletes what has aged past the policy and leaves the rest", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "stale", baseTime.Add(-48*time.Hour), 5)
		insertWidgets(t, client, "fresh", baseTime.Add(-time.Hour), 3)

		sweeper, _ := newTestSweeper(t, client, []Policy{{
			Name:   "widgets",
			Scope:  tenancy.Global(),
			Target: Table{Name: widgetsTable, Column: "created_at"},
			Age:    24 * time.Hour,
		}})

		result, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)

		test.EqOp(t, int64(5), result.Removed)
		must.SliceLen(t, 1, result.Policies)
		test.EqOp(t, "widgets", result.Policies[0].Name)
		test.EqOp(t, widgetsTable, result.Policies[0].Target)
		test.True(t, result.Policies[0].Drained)
		test.EqOp(t, int64(0), result.Policies[0].Backlog)
		test.EqOp(t, int64(3), countWidgets(t, client))
	})

	T.Run("the cutoff moves with the clock", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "widget", baseTime.Add(-2*time.Hour), 4)

		sweeper, stub := newTestSweeper(t, client, []Policy{{
			Name:   "widgets",
			Scope:  tenancy.Global(),
			Target: Table{Name: widgetsTable, Column: "created_at"},
			Age:    24 * time.Hour,
		}})

		// Nothing is old enough yet, which is the assertion: expiry is a
		// function of the injected clock and not of the wall.
		result, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)
		test.EqOp(t, int64(0), result.Removed)
		test.EqOp(t, int64(4), countWidgets(t, client))

		stub.advance(48 * time.Hour)

		result, err = sweeper.Sweep(t.Context())
		must.NoError(t, err)
		test.EqOp(t, int64(4), result.Removed)
		test.EqOp(t, int64(0), countWidgets(t, client))
	})

	T.Run("a row ages out at its stamp plus Age and not before", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		// Two clocks decide this row. The stamp in the column came from the
		// writer — here the test, in a deployment the server or another
		// process — and the cutoff comes from the sweeper's. Age is the
		// distance the policy asks for between them, so the boundary is where a
		// disagreement between the two clocks first changes an answer, and it
		// is the reading worth pinning rather than the forty-eight-hour jump.
		insertWidgets(t, client, "widget", baseTime, 1)

		sweeper, stub := newTestSweeper(t, client, []Policy{{
			Name:   "widgets",
			Scope:  tenancy.Global(),
			Target: Table{Name: widgetsTable, Column: "created_at"},
			Age:    24 * time.Hour,
		}})

		stub.advance(24*time.Hour - time.Second)

		result, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)
		test.EqOp(t, int64(0), result.Removed)

		stub.advance(time.Second)

		// Inclusive on the doomed side: at the instant the row turns Age old it
		// goes, which leaves no instant at which it is neither past the horizon
		// nor short of it.
		result, err = sweeper.Sweep(t.Context())
		must.NoError(t, err)
		test.EqOp(t, int64(1), result.Removed)
		test.EqOp(t, int64(0), countWidgets(t, client))
	})

	T.Run("drains a backlog in bounded batches, pausing between them", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "stale", baseTime.Add(-48*time.Hour), 7)

		sweeper, stub := newTestSweeper(t, client, []Policy{{
			Name:      "widgets",
			Scope:     tenancy.Global(),
			Target:    Table{Name: widgetsTable, Column: "created_at"},
			Age:       24 * time.Hour,
			BatchSize: 3,
		}}, func(s *Sweeper) { s.cfg.BatchPause = primitivesconfig.Duration(250 * time.Millisecond) })

		result, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)

		test.EqOp(t, int64(7), result.Removed)
		// Three batches: 3, 3, then 1 — the short one is how the sweeper learns
		// the target has drained without paying a query to be told so.
		test.EqOp(t, 3, result.Policies[0].Batches)
		test.True(t, result.Policies[0].Drained)

		// Paused between batches and not after the last: the pause protects the
		// database from the next batch, and there isn't one.
		test.Eq(t, []time.Duration{250 * time.Millisecond, 250 * time.Millisecond}, stub.pauses())
	})

	T.Run("stops at the batch cap and reports the backlog it left", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "stale", baseTime.Add(-48*time.Hour), 10)

		sweeper, _ := newTestSweeper(t, client, []Policy{{
			Name:       "widgets",
			Scope:      tenancy.Global(),
			Target:     Table{Name: widgetsTable, Column: "created_at"},
			Age:        24 * time.Hour,
			BatchSize:  2,
			MaxBatches: 3,
		}})

		result, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)

		test.EqOp(t, int64(6), result.Removed)
		test.EqOp(t, 3, result.Policies[0].Batches)
		test.False(t, result.Policies[0].Drained)
		test.EqOp(t, int64(4), result.Policies[0].Backlog)
		test.EqOp(t, int64(4), countWidgets(t, client))
	})

	T.Run("a disabled policy is not run and not reported", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "stale", baseTime.Add(-48*time.Hour), 4)

		sweeper, _ := newTestSweeper(t, client, []Policy{{
			Name:     "widgets",
			Scope:    tenancy.Global(),
			Target:   Table{Name: widgetsTable, Column: "created_at"},
			Age:      24 * time.Hour,
			Disabled: true,
		}})

		result, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)

		test.SliceEmpty(t, result.Policies)
		test.EqOp(t, int64(4), countWidgets(t, client))
	})

	T.Run("a failing policy does not stop the others", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "stale", baseTime.Add(-48*time.Hour), 2)

		sweeper, _ := newTestSweeper(t, client, []Policy{
			{Name: "missing-table", Scope: tenancy.Global(), Target: Table{Name: "absent", Column: "created_at"}},
			{Name: "widgets", Scope: tenancy.Global(), Target: Table{Name: widgetsTable, Column: "created_at"}, Age: 24 * time.Hour},
		})

		result, err := sweeper.Sweep(t.Context())
		test.Error(t, err)

		// The second policy still ran: an unreachable table is not a reason to
		// skip an unrelated one behind it.
		must.SliceLen(t, 2, result.Policies)
		test.EqOp(t, int64(2), result.Removed)
		test.EqOp(t, int64(0), countWidgets(t, client))
	})

	T.Run("reports rows removed before a mid-sweep failure", func(t *testing.T) {
		t.Parallel()

		target := &stubTarget{name: "flaky"}
		target.sweepFunc = func(limit int) (int64, error) {
			if target.sweepCalls == 1 {
				return int64(limit), nil
			}

			return 0, platformerrors.New("the table went away")
		}

		sweeper, _ := newTestSweeper(t, newTestClient(t), []Policy{
			{Name: "flaky", Scope: tenancy.Global(), Target: target, BatchSize: 4},
		})

		result, err := sweeper.Sweep(t.Context())
		test.Error(t, err)

		// The four rows the first batch deleted are gone whether or not the
		// caller is told about them.
		must.SliceLen(t, 1, result.Policies)
		test.EqOp(t, int64(4), result.Policies[0].Removed)
		test.EqOp(t, 1, result.Policies[0].Batches)
		test.False(t, result.Policies[0].Drained)
	})

	T.Run("samples the backlog even when the sweep failed", func(t *testing.T) {
		t.Parallel()

		target := &stubTarget{
			name:        "flaky",
			sweepFunc:   func(int) (int64, error) { return 0, platformerrors.New("locked") },
			backlogFunc: func(int) (int64, error) { return 900, nil },
		}

		sweeper, _ := newTestSweeper(t, newTestClient(t), []Policy{{Name: "flaky", Scope: tenancy.Global(), Target: target}})

		result, err := sweeper.Sweep(t.Context())
		test.Error(t, err)

		// A policy that just failed is precisely the one whose backlog somebody
		// needs to see.
		test.EqOp(t, 1, target.backlogCalls)
		test.EqOp(t, int64(900), result.Policies[0].Backlog)
	})

	T.Run("a failing backlog reading does not fail the sweep", func(t *testing.T) {
		t.Parallel()

		target := &stubTarget{
			name:        "widgets",
			sweepFunc:   func(int) (int64, error) { return 2, nil },
			backlogFunc: func(int) (int64, error) { return 0, platformerrors.New("statement timeout") },
		}

		sweeper, _ := newTestSweeper(t, newTestClient(t), []Policy{{Name: "widgets", Scope: tenancy.Global(), Target: target, BatchSize: 5}})

		result, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)

		// The reading is about the sweep, not part of it. Failing a sweep that
		// deleted rows because the count after it timed out reports the wrong
		// thing.
		test.EqOp(t, int64(2), result.Removed)
		test.EqOp(t, int64(0), result.Policies[0].Backlog)
	})

	T.Run("the backlog ceiling reaches the target", func(t *testing.T) {
		t.Parallel()

		var seen int

		target := &stubTarget{
			name:        "widgets",
			backlogFunc: func(ceiling int) (int64, error) { seen = ceiling; return 0, nil },
		}

		sweeper, err := NewSweeper(t.Context(), &SweeperConfig{BacklogCeiling: 42}, newTestClient(t),
			[]Policy{{Name: "widgets", Scope: tenancy.Global(), Target: target}}, WithSweeperClock(newStubClock()))
		must.NoError(t, err)

		_, err = sweeper.Sweep(t.Context())
		must.NoError(t, err)
		test.EqOp(t, 42, seen)
	})

	T.Run("policies run in registration order", func(t *testing.T) {
		t.Parallel()

		var order []string

		newRecordingTarget := func(name string) *stubTarget {
			return &stubTarget{
				name:      name,
				sweepFunc: func(int) (int64, error) { order = append(order, name); return 0, nil },
			}
		}

		sweeper, _ := newTestSweeper(t, newTestClient(t), []Policy{
			{Name: "children", Scope: tenancy.Global(), Target: newRecordingTarget("children")},
			{Name: "parents", Scope: tenancy.Global(), Target: newRecordingTarget("parents")},
		})

		_, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)

		// The only ordering control a caller has, and the reason a child table
		// can be swept before the parent whose key it references.
		test.Eq(t, []string{"children", "parents"}, order)
	})

	T.Run("a context that expires during the pause stops the policy", func(t *testing.T) {
		t.Parallel()

		target := &stubTarget{name: "widgets", sweepFunc: func(limit int) (int64, error) { return int64(limit), nil }}

		sweeper, stub := newTestSweeper(t, newTestClient(t),
			[]Policy{{Name: "widgets", Scope: tenancy.Global(), Target: target, BatchSize: 1, MaxBatches: 50}})
		stub.pauseExpires = true

		_, err := sweeper.Sweep(t.Context())
		test.ErrorIs(t, err, context.DeadlineExceeded)

		// Without the check, a policy that never drains would run its full
		// batch cap after the scheduler's job timeout asked it to stop.
		test.EqOp(t, 1, target.sweepCalls)
	})

	T.Run("a cancelled context stops the sweep before it deletes anything", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "stale", baseTime.Add(-48*time.Hour), 4)

		sweeper, _ := newTestSweeper(t, client, []Policy{{
			Name:   "widgets",
			Scope:  tenancy.Global(),
			Target: Table{Name: widgetsTable, Column: "created_at"},
			Age:    24 * time.Hour,
		}})

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := sweeper.Sweep(ctx)
		test.ErrorIs(t, err, context.Canceled)
		test.EqOp(t, int64(4), countWidgets(t, client))
	})
}

func TestSweeper_audit(T *testing.T) {
	T.Parallel()

	newRecorder := func(t *testing.T) audit.Recorder {
		t.Helper()

		recorder, err := audit.NewRecorder(dialect.SQLite)
		must.NoError(t, err)

		return recorder
	}

	// readEntries returns the audit entries recorded against the retention
	// resource type.
	readEntries := func(t *testing.T, client database.Client) []*audit.Entry {
		t.Helper()

		reader, err := audit.NewReader(client.Dialect())
		must.NoError(t, err)

		result, err := reader.ListAcrossScopes(t.Context(), client.Reader(),
			&audit.Query{ResourceType: AuditResourceType},
			filtering.DefaultQueryFilter(),
		)
		must.NoError(t, err)

		return result.Data
	}

	T.Run("records what one policy removed", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "stale", baseTime.Add(-48*time.Hour), 5)

		sweeper, _ := newTestSweeper(t, client, []Policy{{
			Name:   "widgets",
			Target: Table{Name: widgetsTable, Column: "created_at"},
			Age:    24 * time.Hour,
			Basis:  "widgets are useless after a day",
			Scope:  tenancy.Of("platform"),
		}}, WithSweeperAuditRecorder(newRecorder(t)))

		_, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)

		entries := readEntries(t, client)
		must.SliceLen(t, 1, entries)

		entry := entries[0]
		test.EqOp(t, audit.EventDeleted, entry.EventType)
		test.EqOp(t, AuditResourceType, entry.ResourceType)
		test.EqOp(t, "widgets", entry.ResourceID)
		test.EqOp(t, tenancy.Of("platform"), entry.Scope)
		test.EqOp(t, DefaultAuditActorID, entry.Actor.ID)
		test.EqOp(t, audit.ActorSystem, entry.Actor.Type)
		test.EqOp(t, "5", entry.Metadata["rows_removed"])
		test.EqOp(t, widgetsTable, entry.Metadata["target"])
		test.EqOp(t, "24h0m0s", entry.Metadata["age"])
		test.EqOp(t, "true", entry.Metadata["drained"])

		// The basis is the difference between evidence of a deletion and
		// evidence of a policy.
		test.EqOp(t, "widgets are useless after a day", entry.Metadata["basis"])
	})

	T.Run("records nothing for a policy that removed nothing", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		sweeper, _ := newTestSweeper(t, client, []Policy{{
			Name:   "widgets",
			Scope:  tenancy.Global(),
			Target: Table{Name: widgetsTable, Column: "created_at"},
			Age:    24 * time.Hour,
		}}, WithSweeperAuditRecorder(newRecorder(t)))

		_, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)

		// A nightly entry per policy saying zero would, within a year, be most
		// of what the audit log contains.
		test.SliceEmpty(t, readEntries(t, client))
	})

	T.Run("records the deletion even when a later batch failed", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		target := &stubTarget{name: "widgets"}
		target.sweepFunc = func(limit int) (int64, error) {
			if target.sweepCalls == 1 {
				return int64(limit), nil
			}

			return 0, platformerrors.New("locked")
		}

		sweeper, _ := newTestSweeper(t, client, []Policy{{Name: "widgets", Scope: tenancy.Global(), Target: target, BatchSize: 3}},
			WithSweeperAuditRecorder(newRecorder(t)))

		_, err := sweeper.Sweep(t.Context())
		test.Error(t, err)

		entries := readEntries(t, client)
		must.SliceLen(t, 1, entries)
		test.EqOp(t, "3", entries[0].Metadata["rows_removed"])
		test.EqOp(t, "false", entries[0].Metadata["drained"])
	})

	T.Run("the actor can be named", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "stale", baseTime.Add(-48*time.Hour), 1)

		sweeper, _ := newTestSweeper(t, client, []Policy{{
			Name:   "widgets",
			Scope:  tenancy.Global(),
			Target: Table{Name: widgetsTable, Column: "created_at"},
			Age:    24 * time.Hour,
		}},
			WithSweeperAuditRecorder(newRecorder(t)),
			WithSweeperActor(audit.Actor{ID: "billing-worker", Type: audit.ActorService}),
		)

		_, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)

		entries := readEntries(t, client)
		must.SliceLen(t, 1, entries)
		test.EqOp(t, "billing-worker", entries[0].Actor.ID)
		test.EqOp(t, audit.ActorService, entries[0].Actor.Type)
	})

	T.Run("sweeps without a recorder", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "stale", baseTime.Add(-48*time.Hour), 2)

		sweeper, _ := newTestSweeper(t, client, []Policy{{
			Name:   "widgets",
			Scope:  tenancy.Global(),
			Target: Table{Name: widgetsTable, Column: "created_at"},
			Age:    24 * time.Hour,
		}})

		result, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)
		test.EqOp(t, int64(2), result.Removed)
	})
}

func TestSweeper_Job(T *testing.T) {
	T.Parallel()

	T.Run("renders a scheduled job that runs the sweep", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "stale", baseTime.Add(-48*time.Hour), 3)

		sweeper, _ := newTestSweeper(t, client, []Policy{{
			Name:   "widgets",
			Scope:  tenancy.Global(),
			Target: Table{Name: widgetsTable, Column: "created_at"},
			Age:    24 * time.Hour,
		}})

		job := sweeper.Job(jobs.MustCron("0 4 * * *"), 30*time.Minute)

		test.EqOp(t, DefaultSweepJobName, job.Name)
		test.EqOp(t, 30*time.Minute, job.LeaseTTL)
		must.NotNil(t, job.Schedule)

		must.NoError(t, job.Run(t.Context()))
		test.EqOp(t, int64(0), countWidgets(t, client))
	})

	T.Run("the job reports the sweep's failure", func(t *testing.T) {
		t.Parallel()

		sweeper, _ := newTestSweeper(t, newTestClient(t), []Policy{
			{Name: "missing-table", Scope: tenancy.Global(), Target: Table{Name: "absent", Column: "created_at"}},
		})

		test.Error(t, sweeper.Job(jobs.MustCron("0 4 * * *"), time.Minute).Run(t.Context()))
	})
}

func TestSweeper_Policies(T *testing.T) {
	T.Parallel()

	T.Run("returns a copy the caller cannot use to disable a policy", func(t *testing.T) {
		t.Parallel()

		sweeper, _ := newTestSweeper(t, newTestClient(t), []Policy{
			{Name: "widgets", Scope: tenancy.Global(), Target: Table{Name: widgetsTable, Column: "created_at"}},
		})

		reported := sweeper.Policies()
		must.SliceLen(t, 1, reported)
		reported[0].Disabled = true

		test.False(t, sweeper.Policies()[0].Disabled)
	})
}

func TestSweeper_Report(T *testing.T) {
	T.Parallel()

	T.Run("samples every policy's cutoff and backlog", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		// Two cohorts: one old enough for both policies, one old enough only
		// for the shorter window. The two cutoffs are what tell them apart, and
		// the report is where a policy author reads them.
		insertWidgets(t, client, "ancient", baseTime.Add(-72*time.Hour), 4)
		insertWidgets(t, client, "recent", baseTime.Add(-2*time.Hour), 3)

		sweeper, _ := newTestSweeper(t, client, []Policy{
			{
				Name:   "widgets-daily",
				Scope:  tenancy.Global(),
				Target: Table{Name: widgetsTable, Column: "created_at"},
				Age:    24 * time.Hour,
			},
			{
				Name:   "widgets-hourly",
				Scope:  tenancy.Global(),
				Target: Table{Name: widgetsTable, Column: "created_at"},
				Age:    time.Hour,
			},
		})

		report, err := sweeper.Report(t.Context())
		must.NoError(t, err)
		must.SliceLen(t, 2, report.Policies)

		test.EqOp(t, "widgets-daily", report.Policies[0].Name)
		test.EqOp(t, widgetsTable, report.Policies[0].Target)
		test.EqOp(t, baseTime.Add(-24*time.Hour), report.Policies[0].Cutoff)
		test.EqOp(t, int64(4), report.Policies[0].Backlog)

		test.EqOp(t, "widgets-hourly", report.Policies[1].Name)
		test.EqOp(t, baseTime.Add(-time.Hour), report.Policies[1].Cutoff)
		test.EqOp(t, int64(7), report.Policies[1].Backlog)

		test.EqOp(t, int64(11), report.Backlog)
	})

	T.Run("deletes nothing and writes no audit entry", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "stale", baseTime.Add(-48*time.Hour), 5)

		recorder, err := audit.NewRecorder(dialect.SQLite)
		must.NoError(t, err)

		sweeper, c := newTestSweeper(t, client, []Policy{{
			Name:   "widgets",
			Scope:  tenancy.Global(),
			Target: Table{Name: widgetsTable, Column: "created_at"},
			Age:    24 * time.Hour,
		}}, WithSweeperAuditRecorder(recorder))

		report, err := sweeper.Report(t.Context())
		must.NoError(t, err)
		test.EqOp(t, int64(5), report.Policies[0].Backlog)

		// The rows the policy would have taken are all still there.
		test.EqOp(t, int64(5), countWidgets(t, client))

		// And nothing was recorded about considering them: a preview is not an
		// event, and the log the real entries have to be findable in is where
		// that distinction is paid for.
		reader, err := audit.NewReader(client.Dialect())
		must.NoError(t, err)

		entries, err := reader.ListAcrossScopes(t.Context(), client.Reader(),
			&audit.Query{ResourceType: AuditResourceType},
			filtering.DefaultQueryFilter(),
		)
		must.NoError(t, err)
		test.SliceEmpty(t, entries.Data)

		// No batches means no pacing, either.
		test.SliceEmpty(t, c.pauses())
	})

	T.Run("never calls Sweep", func(t *testing.T) {
		t.Parallel()

		target := &stubTarget{name: "widgets", backlogFunc: func(int) (int64, error) { return 9, nil }}

		sweeper, _ := newTestSweeper(t, newTestClient(t), []Policy{{
			Name:   "widgets",
			Scope:  tenancy.Global(),
			Target: target,
			Age:    time.Hour,
		}})

		report, err := sweeper.Report(t.Context())
		must.NoError(t, err)

		test.EqOp(t, 0, target.sweepCalls)
		test.EqOp(t, 1, target.backlogCalls)
		test.EqOp(t, int64(9), report.Backlog)
	})

	T.Run("samples at the configured ceiling", func(t *testing.T) {
		t.Parallel()

		var sampled int
		target := &stubTarget{name: "widgets", backlogFunc: func(ceiling int) (int64, error) {
			sampled = ceiling

			return int64(ceiling), nil
		}}

		c := newStubClock()
		sweeper, err := NewSweeper(t.Context(), &SweeperConfig{BacklogCeiling: 17}, newTestClient(t), []Policy{{
			Name:   "widgets",
			Scope:  tenancy.Global(),
			Target: target,
			Age:    time.Hour,
		}}, WithSweeperClock(c))
		must.NoError(t, err)

		report, err := sweeper.Report(t.Context())
		must.NoError(t, err)

		test.EqOp(t, 17, sampled)
		test.EqOp(t, int64(17), report.Policies[0].Backlog)
	})

	T.Run("reports disabled policies", func(t *testing.T) {
		t.Parallel()

		client := newTestClient(t)

		insertWidgets(t, client, "stale", baseTime.Add(-48*time.Hour), 6)

		sweeper, _ := newTestSweeper(t, client, []Policy{{
			Name:     "widgets",
			Scope:    tenancy.Global(),
			Target:   Table{Name: widgetsTable, Column: "created_at"},
			Age:      24 * time.Hour,
			Disabled: true,
		}})

		// A sweep leaves it out entirely; a report is what somebody deciding
		// whether to turn it on reads, so it is present and says so.
		result, err := sweeper.Sweep(t.Context())
		must.NoError(t, err)
		test.SliceEmpty(t, result.Policies)

		report, err := sweeper.Report(t.Context())
		must.NoError(t, err)
		must.SliceLen(t, 1, report.Policies)
		test.True(t, report.Policies[0].Disabled)
		test.EqOp(t, int64(6), report.Policies[0].Backlog)
	})

	T.Run("tracks the clock", func(t *testing.T) {
		t.Parallel()

		sweeper, c := newTestSweeper(t, newTestClient(t), []Policy{{
			Name:   "widgets",
			Scope:  tenancy.Global(),
			Target: Table{Name: widgetsTable, Column: "created_at"},
			Age:    24 * time.Hour,
		}})

		report, err := sweeper.Report(t.Context())
		must.NoError(t, err)
		test.EqOp(t, baseTime.Add(-24*time.Hour), report.Policies[0].Cutoff)

		c.advance(time.Hour)

		report, err = sweeper.Report(t.Context())
		must.NoError(t, err)
		test.EqOp(t, baseTime.Add(-23*time.Hour), report.Policies[0].Cutoff)
	})

	T.Run("a policy that cannot be sampled does not stop the others", func(t *testing.T) {
		t.Parallel()

		boom := platformerrors.New("backlog unavailable")

		failing := &stubTarget{name: "broken", backlogFunc: func(int) (int64, error) { return 0, boom }}
		working := &stubTarget{name: "widgets", backlogFunc: func(int) (int64, error) { return 4, nil }}

		sweeper, _ := newTestSweeper(t, newTestClient(t), []Policy{
			{Name: "broken", Scope: tenancy.Global(), Target: failing, Age: time.Hour},
			{Name: "widgets", Scope: tenancy.Global(), Target: working, Age: time.Hour},
		})

		report, err := sweeper.Report(t.Context())
		test.ErrorIs(t, err, boom)

		// The report still describes everything it could sample, and the policy
		// it could not is present with a zero it did not earn — which is why
		// the error is returned rather than folded into the number.
		must.NotNil(t, report)
		must.SliceLen(t, 2, report.Policies)
		test.EqOp(t, int64(0), report.Policies[0].Backlog)
		test.EqOp(t, int64(4), report.Policies[1].Backlog)
		test.EqOp(t, int64(4), report.Backlog)
	})
}
