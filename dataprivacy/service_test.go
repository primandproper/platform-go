package dataprivacy

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/primandproper/primitives-go/v3/compression"
	primitivesconfig "github.com/primandproper/primitives-go/v3/config"
	"github.com/primandproper/primitives-go/v3/database"
	"github.com/primandproper/primitives-go/v3/identifiers"
	"github.com/primandproper/primitives-go/v3/tenancy"
	"github.com/primandproper/primitives-go/v3/uploads/objectstorage"

	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
)

// newTestService builds a Service over a live store, the stub clock, and an
// operations service that records what was started rather than running it.
func newTestService(
	t *testing.T,
	cfg *ServiceConfig,
	opts ...ServiceOption,
) (Service, database.Client, Store, *stubClock) {
	t.Helper()

	svc, client, store, stub, _ := newTestServiceWithOperations(t, cfg, opts...)

	return svc, client, store, stub
}

// newTestServiceWithOperations is newTestService for the tests that care what
// reached the operations service.
func newTestServiceWithOperations(
	t *testing.T,
	cfg *ServiceConfig,
	opts ...ServiceOption,
) (Service, database.Client, Store, *stubClock, *stubOperations) {
	t.Helper()

	env := newSQLiteEnv(t)
	store := env.newStore(t)
	stub := newStubClock()
	ops := newStubOperations()

	svc, err := NewService(t.Context(), cfg, env.client, store, ops,
		append([]ServiceOption{WithServiceClock(stub)}, opts...)...)
	must.NoError(t, err)

	return svc, env.client, store, stub, ops
}

func TestService_Submit(T *testing.T) {
	T.Parallel()

	T.Run("an export starts an operation immediately", func(t *testing.T) {
		t.Parallel()

		svc, client, store, _, ops := newTestServiceWithOperations(t, &ServiceConfig{})

		req, err := svc.Submit(t.Context(), testScope, testSubject, RequestExport)
		must.NoError(t, err)

		test.EqOp(t, StatusInProgress, req.Status)
		test.EqOp(t, RequestExport, req.Type)
		test.True(t, req.CreatedAt.Equal(baseTime))
		test.True(t, req.DueAt.Equal(baseTime.Add(DefaultResponseWindow)))

		// The operation is what the caller polls, so its ID has to come back and
		// has to be on the row — a request in progress with nothing to watch is
		// the failure this transaction exists to prevent.
		must.StrNotEqFold(t, "", req.OperationID)

		read, err := store.Get(t.Context(), client.Reader(), testScopePtr, req.ID)
		must.NoError(t, err)
		test.EqOp(t, req.OperationID, read.OperationID)

		started := ops.startedOperations()
		must.SliceLen(t, 1, started)
		test.EqOp(t, KindExport, started[0].kind)

		// The operation carries the request ID and nothing else about the
		// subject: the runner reads the rest from the row, which is the one
		// place that data has to live.
		job, ok := started[0].request.(Job)
		must.True(t, ok)
		test.EqOp(t, req.ID, job.RequestID)

		test.Eq(t, []string{req.OperationID}, ops.enqueuedIDs())
	})

	T.Run("an erasure is queued when no confirmation window is set", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _ := newTestService(t, &ServiceConfig{})

		req, err := svc.Submit(t.Context(), testScope, testSubject, RequestErasure)
		must.NoError(t, err)

		// Zero window is the default; Confirm is never needed.
		test.EqOp(t, StatusInProgress, req.Status)
		test.True(t, req.ExpiresAt.IsZero())
		must.StrNotEqFold(t, "", req.OperationID)
	})

	T.Run("an erasure waits for confirmation when a window is set", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _ := newTestService(t, &ServiceConfig{ConfirmationWindow: primitivesconfig.Duration(72 * time.Hour)})

		req, err := svc.Submit(t.Context(), testScope, testSubject, RequestErasure)
		must.NoError(t, err)

		test.EqOp(t, StatusAwaitingConfirmation, req.Status)
		test.True(t, req.ExpiresAt.Equal(baseTime.Add(72*time.Hour)))

		// No operation yet: until somebody confirms it, there is nothing to run.
		// Folding this state into the operation would have meant an operation
		// that exists in order to not run.
		test.EqOp(t, "", req.OperationID)
	})

	T.Run("an export is never held for confirmation", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _ := newTestService(t, &ServiceConfig{ConfirmationWindow: primitivesconfig.Duration(72 * time.Hour)})

		// An export is reversible in the only sense that matters — it can be
		// expired and re-run — so confirming one costs a round trip and buys
		// nothing.
		req, err := svc.Submit(t.Context(), testScope, testSubject, RequestExport)
		must.NoError(t, err)

		test.EqOp(t, StatusInProgress, req.Status)
	})

	T.Run("the response window differs per request type", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _ := newTestService(t, &ServiceConfig{
			ExportResponseWindow:  primitivesconfig.Duration(30 * 24 * time.Hour),
			ErasureResponseWindow: primitivesconfig.Duration(45 * 24 * time.Hour),
		})

		export, err := svc.Submit(t.Context(), testScope, testSubject, RequestExport)
		must.NoError(t, err)

		erasure, err := svc.Submit(t.Context(), testScope, testSubject, RequestErasure)
		must.NoError(t, err)

		test.True(t, export.DueAt.Equal(baseTime.Add(30*24*time.Hour)))
		test.True(t, erasure.DueAt.Equal(baseTime.Add(45*24*time.Hour)))
	})

	T.Run("rejects an empty subject", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _ := newTestService(t, &ServiceConfig{})

		// A request about nobody would fan out over every collector asking for
		// the empty string's data — which some of them will answer.
		_, err := svc.Submit(t.Context(), testScope, Subject{}, RequestExport)
		test.ErrorIs(t, err, ErrEmptySubjectID)
	})

	T.Run("rejects an unknown request type", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _ := newTestService(t, &ServiceConfig{})

		_, err := svc.Submit(t.Context(), testScope, testSubject, RequestType("rectification"))
		test.ErrorIs(t, err, ErrUnknownRequestType)
	})
}

func TestService_Confirmation(T *testing.T) {
	T.Parallel()

	T.Run("confirm starts the erasure's operation", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, ops := newTestServiceWithOperations(t, &ServiceConfig{ConfirmationWindow: primitivesconfig.Duration(72 * time.Hour)})

		submitted, err := svc.Submit(t.Context(), testScope, testSubject, RequestErasure)
		must.NoError(t, err)
		must.SliceEmpty(t, ops.startedOperations())

		confirmed, err := svc.Confirm(t.Context(), testScopePtr, submitted.ID)
		must.NoError(t, err)

		test.EqOp(t, StatusInProgress, confirmed.Status)
		must.StrNotEqFold(t, "", confirmed.OperationID)

		started := ops.startedOperations()
		must.SliceLen(t, 1, started)
		test.EqOp(t, KindErasure, started[0].kind)
		test.Eq(t, []string{confirmed.OperationID}, ops.enqueuedIDs())
	})

	T.Run("cancel withdraws the erasure", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _ := newTestService(t, &ServiceConfig{ConfirmationWindow: primitivesconfig.Duration(72 * time.Hour)})

		submitted, err := svc.Submit(t.Context(), testScope, testSubject, RequestErasure)
		must.NoError(t, err)

		cancelled, err := svc.Cancel(t.Context(), testScopePtr, submitted.ID)
		must.NoError(t, err)

		test.EqOp(t, StatusCancelled, cancelled.Status)
	})

	// A request already running is stopped through its operation, and the
	// operation belongs to the subject rather than to the request's own
	// confinement — start names the subject, so cancelling has to name it too.
	// A cancellation under the wrong scope reads as an operation that does not
	// exist and stops nothing at all.
	T.Run("cancelling an in-flight request stops its operation under the subject", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _, ops := newTestServiceWithOperations(t, &ServiceConfig{})

		submitted, err := svc.Submit(t.Context(), testScope, testSubject, RequestExport)
		must.NoError(t, err)
		must.EqOp(t, StatusInProgress, submitted.Status)

		cancelled, err := svc.Cancel(t.Context(), testScopePtr, submitted.ID)
		must.NoError(t, err)

		// The row stays in progress: the work has not stopped yet, and the
		// runner is what moves it when it does.
		test.EqOp(t, StatusInProgress, cancelled.Status)

		asked := ops.cancelledOperations()
		must.SliceLen(t, 1, asked)
		test.EqOp(t, submitted.OperationID, asked[0].id)
		test.EqOp(t, tenancy.Of(testSubject.ID), asked[0].scope)
	})

	T.Run("confirming twice is refused", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _ := newTestService(t, &ServiceConfig{ConfirmationWindow: primitivesconfig.Duration(72 * time.Hour)})

		submitted, err := svc.Submit(t.Context(), testScope, testSubject, RequestErasure)
		must.NoError(t, err)

		_, err = svc.Confirm(t.Context(), testScopePtr, submitted.ID)
		must.NoError(t, err)

		// The guard is in the predicate rather than a read-then-write, so a
		// subject clicking twice cannot queue the erasure twice.
		_, err = svc.Confirm(t.Context(), testScopePtr, submitted.ID)
		test.ErrorIs(t, err, ErrNotAwaitingConfirmation)
	})

	T.Run("confirming a request that was never two-phase is refused", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _ := newTestService(t, &ServiceConfig{})

		submitted, err := svc.Submit(t.Context(), testScope, testSubject, RequestErasure)
		must.NoError(t, err)

		_, err = svc.Confirm(t.Context(), testScopePtr, submitted.ID)
		test.ErrorIs(t, err, ErrNotAwaitingConfirmation)
	})
}

func TestService_Artifacts(T *testing.T) {
	T.Parallel()

	// completedExport wires a Service over a store holding one completed export
	// whose artifact is already in the bucket.
	completedExport := func(t *testing.T, uploader *memoryUploader, opts ...ServiceOption) (Service, *Request) {
		t.Helper()

		env := newSQLiteEnv(t)
		store := env.newStore(t)
		stub := newStubClock()

		base := []ServiceOption{WithServiceClock(stub), WithServiceUploadManager(uploader)}

		svc, err := NewService(t.Context(), &ServiceConfig{}, env.client, store, newStubOperations(), append(base, opts...)...)
		must.NoError(t, err)

		req := newRequest(identifiers.New(), RequestExport, testSubject, baseTime)
		req.Status = StatusCompleted
		req.ArtifactRef = "dataprivacy/exports/" + req.ID + ".json"
		req.ExpiresAt = baseTime.Add(DefaultArtifactTTL)
		saveRequest(t, env.client, store, req)

		return svc, req
	}

	T.Run("download mints a signed URL", func(t *testing.T) {
		t.Parallel()

		uploader := &signingUploader{memoryUploader: newMemoryUploader()}

		svc, req := completedExport(t, uploader.memoryUploader, WithServiceUploadManager(uploader))

		must.NoError(t, uploader.Save(t.Context(), req.ArtifactRef, strings.NewReader(`{"data":{}}`)))

		url, err := svc.Download(t.Context(), testScopePtr, req.ID)
		must.NoError(t, err)

		test.StrContains(t, url, req.ArtifactRef)
		test.StrContains(t, url, DefaultSignedURLTTL.String())
	})

	T.Run("download refuses when artifacts are encrypted", func(t *testing.T) {
		t.Parallel()

		uploader := &signingUploader{memoryUploader: newMemoryUploader()}

		encryptor, err := newTestEncryptorDecryptor([]byte("0123456789abcdef0123456789abcdef"))
		must.NoError(t, err)

		svc, req := completedExport(t, uploader.memoryUploader,
			WithServiceUploadManager(uploader),
			WithServiceDecryptor(encryptor),
		)

		// A subject following that link gets base64 ciphertext and finds out
		// some days into a statutory window.
		_, err = svc.Download(t.Context(), testScopePtr, req.ID)
		test.ErrorIs(t, err, ErrArtifactEncrypted)
	})

	T.Run("download refuses a provider that cannot sign", func(t *testing.T) {
		t.Parallel()

		uploader := newMemoryUploader()

		svc, req := completedExport(t, uploader)

		_, err := svc.Download(t.Context(), testScopePtr, req.ID)
		test.ErrorIs(t, err, ErrNoURLSigner)
	})

	T.Run("download refuses a provider that implements signing and cannot do it", func(t *testing.T) {
		t.Parallel()

		// objectstorage's memory provider, which is the shape of its filesystem
		// one too: it satisfies uploads.URLSigner and refuses at the call.
		uploader, err := objectstorage.NewUploadManager(t.Context(), &objectstorage.Config{
			Provider:   objectstorage.MemoryProvider,
			BucketName: "exports",
		})
		must.NoError(t, err)

		svc, req := completedExport(t, newMemoryUploader(), WithServiceUploadManager(uploader))

		_, err = svc.Download(t.Context(), testScopePtr, req.ID)
		test.ErrorIs(t, err, ErrNoURLSigner)
	})

	T.Run("open reverses compression and encryption", func(t *testing.T) {
		t.Parallel()

		compressor, err := compression.NewCompressor(compression.AlgorithmZstd)
		must.NoError(t, err)

		encryptor, err := newTestEncryptorDecryptor([]byte("0123456789abcdef0123456789abcdef"))
		must.NoError(t, err)

		uploader := newMemoryUploader()

		svc, req := completedExport(t, uploader,
			WithServiceCompressor(compressor),
			WithServiceDecryptor(encryptor),
		)

		// Write through the same pipeline the Worker would.
		writer := &packager{compressor: compressor, encryptor: encryptor}

		stored, err := writer.encode(t.Context(), &Document{
			Data:     map[string]json.RawMessage{"identity": json.RawMessage(`{"email":"a@example.com"}`)},
			Manifest: Manifest{Format: DocumentFormat, RequestID: req.ID},
		}, req.ID)
		must.NoError(t, err)

		must.NoError(t, uploader.Save(t.Context(), req.ArtifactRef, bytes.NewReader(stored)))

		reader, err := svc.Open(t.Context(), testScopePtr, req.ID)
		must.NoError(t, err)

		defer func() { _ = reader.Close() }()

		content, err := io.ReadAll(reader)
		must.NoError(t, err)

		test.StrContains(t, string(content), DocumentFormat)
	})

	T.Run("an expired export has no artifact", func(t *testing.T) {
		t.Parallel()

		env := newSQLiteEnv(t)
		store := env.newStore(t)

		svc, err := NewService(t.Context(), &ServiceConfig{}, env.client, store, newStubOperations(),
			WithServiceUploadManager(newMemoryUploader()))
		must.NoError(t, err)

		req := newRequest(identifiers.New(), RequestExport, testSubject, baseTime)
		req.Status = StatusExpired
		saveRequest(t, env.client, store, req)

		_, err = svc.Download(t.Context(), testScopePtr, req.ID)
		test.ErrorIs(t, err, ErrArtifactUnavailable)

		_, err = svc.Open(t.Context(), testScopePtr, req.ID)
		test.ErrorIs(t, err, ErrArtifactUnavailable)
	})

	T.Run("an erasure has no artifact", func(t *testing.T) {
		t.Parallel()

		env := newSQLiteEnv(t)
		store := env.newStore(t)

		svc, err := NewService(t.Context(), &ServiceConfig{}, env.client, store, newStubOperations(),
			WithServiceUploadManager(newMemoryUploader()))
		must.NoError(t, err)

		req := newRequest(identifiers.New(), RequestErasure, testSubject, baseTime)
		req.Status = StatusCompleted
		saveRequest(t, env.client, store, req)

		_, err = svc.Open(t.Context(), testScopePtr, req.ID)
		test.ErrorIs(t, err, ErrArtifactUnavailable)
	})
}

func TestService_Get(T *testing.T) {
	T.Parallel()

	T.Run("reports a missing request", func(t *testing.T) {
		t.Parallel()

		svc, _, _, _ := newTestService(t, &ServiceConfig{})

		_, err := svc.Get(t.Context(), testScopePtr, "nope")
		test.True(t, errors.Is(err, ErrRequestNotFound))
	})
}

func TestNewService(T *testing.T) {
	T.Parallel()

	T.Run("refuses a nil store", func(t *testing.T) {
		t.Parallel()

		env := newSQLiteEnv(t)

		_, err := NewService(t.Context(), &ServiceConfig{}, env.client, nil, newStubOperations())
		test.ErrorIs(t, err, ErrNilStore)
	})

	T.Run("refuses a nil database client", func(t *testing.T) {
		t.Parallel()

		env := newSQLiteEnv(t)

		// The service opens its own transactions now that Store has no
		// WithTransaction to borrow one from, so a client is required rather
		// than optional.
		_, err := NewService(t.Context(), &ServiceConfig{}, nil, env.newStore(t), newStubOperations())
		test.ErrorIs(t, err, ErrNilDatabaseClient)
	})

	T.Run("refuses a nil config", func(t *testing.T) {
		t.Parallel()

		env := newSQLiteEnv(t)

		_, err := NewService(t.Context(), nil, env.client, env.newStore(t), newStubOperations())
		test.Error(t, err)
	})
}
