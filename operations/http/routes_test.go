package http

import (
	"context"
	"encoding/json"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/primandproper/platform-go/v15/operations"
	operationsmock "github.com/primandproper/platform-go/v15/operations/mock"

	primitivesconfig "github.com/primandproper/primitives-go/v3/config"
	"github.com/primandproper/primitives-go/v3/encoding"
	platformerrors "github.com/primandproper/primitives-go/v3/errors"
	"github.com/primandproper/primitives-go/v3/eventstream/sse"
	"github.com/primandproper/primitives-go/v3/filtering"
	"github.com/primandproper/primitives-go/v3/routing"
	"github.com/primandproper/primitives-go/v3/routing/backends/chi"
	"github.com/primandproper/primitives-go/v3/tenancy"

	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
)

// ownerKey is the context key these tests put an owner under, standing in for
// whatever a consumer's authentication middleware does.
type ownerContextKey struct{}

// resolverFromContext is the OwnerResolver the tests wire in.
func resolverFromContext(ctx context.Context) (tenancy.Scope, error) {
	owner, ok := ctx.Value(ownerContextKey{}).(tenancy.Scope)
	if !ok {
		return tenancy.Scope{}, platformerrors.New("no owner on the request")
	}

	return owner, nil
}

// asOwner wraps a handler so every request under it carries an owner.
func asOwner(owner tenancy.Scope, next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(res nethttp.ResponseWriter, req *nethttp.Request) {
		next.ServeHTTP(res, req.WithContext(context.WithValue(req.Context(), ownerContextKey{}, owner)))
	})
}

// mount builds a router with the handlers on it, under an owner who holds every
// permission the surface declares. A test about the grants passes an enforcer
// of its own, which replaces this one.
func mount(t *testing.T, svc operations.Service, owner tenancy.Scope, opts ...Option) nethttp.Handler {
	t.Helper()

	backend := chi.NewBackend(&chi.Config{ServiceName: "operations-test"})
	router := routing.New(backend, encoding.NewServerEncoderDecoder(encoding.ContentTypeJSON))

	handlers, err := New(svc, append([]Option{
		WithOwnerResolver(resolverFromContext),
		WithEnforcer(enforcerGranting(t, PermissionListOperations, PermissionCancelOperations)),
	}, opts...)...)
	must.NoError(t, err)

	handlers.Mount(router)

	must.NoError(t, router.Err())

	return asOwner(owner, router.Handler())
}

// serviceReturning is a Service mock whose Get answers with one operation, to
// the scope that owns it and to nobody else.
//
// The scope narrowing is here rather than in the handler because that is where
// it now lives: the statement binds it, so an operation in another tenant is a
// row the read does not return. A stub that answered any scope would be testing
// a handler comparison this package no longer makes.
func serviceReturning(op *operations.Operation) *operationsmock.ServiceMock {
	svc := &operationsmock.ServiceMock{}

	svc.GetFunc = func(_ context.Context, scope tenancy.Scope, id string) (*operations.Operation, error) {
		if op != nil && op.ID == id && op.Owner == scope {
			return op, nil
		}

		return nil, platformerrors.Wrapf(operations.ErrOperationNotFound, "operation %q", id)
	}

	return svc
}

func TestNew(T *testing.T) {
	T.Parallel()

	T.Run("rejects a nil service", func(t *testing.T) {
		t.Parallel()

		_, err := New(nil, WithOwnerResolver(GlobalOwner))

		test.ErrorIs(t, err, operations.ErrNilService)
	})

	// The resolver has no default on purpose: a default of "no scoping" would
	// make the safe wiring and the wiring that serves every tenant's operations
	// to anyone look identical.
	T.Run("requires an owner resolver", func(t *testing.T) {
		t.Parallel()

		_, err := New(&operationsmock.ServiceMock{})

		test.ErrorIs(t, err, ErrNilOwnerResolver)
	})

	T.Run("GlobalOwner is a resolver", func(t *testing.T) {
		t.Parallel()

		handlers, err := New(&operationsmock.ServiceMock{}, WithOwnerResolver(GlobalOwner))

		must.NoError(t, err)
		must.NotNil(t, handlers)

		owner, err := GlobalOwner(t.Context())
		must.NoError(t, err)
		// The global scope rather than the zero one: it is a scope that binds,
		// and it matches only itself.
		test.EqOp(t, tenancy.Global(), owner)
	})
}

func TestHandlers_get(T *testing.T) {
	T.Parallel()

	T.Run("serves the owner's own operation", func(t *testing.T) {
		t.Parallel()

		op := &operations.Operation{ID: "op1", Owner: tenancy.Of("u1"), Kind: "export", State: operations.StateRunning}
		handler := mount(t, serviceReturning(op), tenancy.Of("u1"))

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), nethttp.MethodGet, "/operations/op1", nethttp.NoBody))

		test.EqOp(t, nethttp.StatusOK, res.Code)
		test.StrContains(t, res.Body.String(), `"id":"op1"`)
		test.StrContains(t, res.Body.String(), `"done":false`)
	})

	// The scope this handler resolves is the one the service is asked with, and
	// nothing is compared afterwards. That comparison used to be here; the test
	// it left behind would have passed against a store that returned every
	// tenant's row, which is why this one asserts on the argument instead.
	T.Run("the resolved scope is what the read is made with", func(t *testing.T) {
		t.Parallel()

		svc := &operationsmock.ServiceMock{}

		var asked tenancy.Scope

		svc.GetFunc = func(_ context.Context, scope tenancy.Scope, id string) (*operations.Operation, error) {
			asked = scope

			return &operations.Operation{ID: id, Owner: scope, State: operations.StateRunning}, nil
		}

		handler := mount(t, svc, tenancy.Of("u1"))

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), nethttp.MethodGet, "/operations/op1", nethttp.NoBody))

		test.EqOp(t, nethttp.StatusOK, res.Code)
		test.EqOp(t, tenancy.Of("u1"), asked)
	})

	// The one that matters: a 403 for an operation that exists and a 404 for one
	// that does not is an oracle telling whoever is guessing IDs which of their
	// guesses are real. Both answers have to be the same.
	T.Run("somebody else's operation is a 404, not a 403", func(t *testing.T) {
		t.Parallel()

		op := &operations.Operation{ID: "op1", Owner: tenancy.Of("u1"), Kind: "export", State: operations.StateRunning}
		handler := mount(t, serviceReturning(op), tenancy.Of("u2"))

		theirs := httptest.NewRecorder()
		handler.ServeHTTP(theirs, httptest.NewRequestWithContext(t.Context(), nethttp.MethodGet, "/operations/op1", nethttp.NoBody))

		missing := httptest.NewRecorder()
		handler.ServeHTTP(missing, httptest.NewRequestWithContext(t.Context(), nethttp.MethodGet, "/operations/nope", nethttp.NoBody))

		test.EqOp(t, nethttp.StatusNotFound, theirs.Code)
		test.EqOp(t, nethttp.StatusNotFound, missing.Code)
		test.EqOp(t, theirs.Body.String(), missing.Body.String())
	})

	T.Run("a resolver that fails fails the request", func(t *testing.T) {
		t.Parallel()

		op := &operations.Operation{ID: "op1", Owner: tenancy.Of("u1"), State: operations.StateRunning}

		backend := chi.NewBackend(&chi.Config{ServiceName: "operations-test"})
		router := routing.New(backend, encoding.NewServerEncoderDecoder(encoding.ContentTypeJSON))

		handlers, err := New(serviceReturning(op), WithOwnerResolver(resolverFromContext))
		must.NoError(t, err)

		handlers.Mount(router)

		// No owner on the context at all, which is what an unauthenticated
		// request reaching this surface looks like.
		res := httptest.NewRecorder()
		router.Handler().ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), nethttp.MethodGet, "/operations/op1", nethttp.NoBody))

		test.Greater(t, 399, res.Code)
	})
}

func TestHandlers_cancel(T *testing.T) {
	T.Parallel()

	T.Run("hands the resolved owner to the service and reads nothing first", func(t *testing.T) {
		t.Parallel()

		op := &operations.Operation{ID: "op1", Owner: tenancy.Of("u1"), State: operations.StateRunning}

		svc := serviceReturning(op)

		var (
			cancelled   string
			cancelScope tenancy.Scope
		)

		svc.CancelFunc = func(_ context.Context, scope tenancy.Scope, id string) (*operations.Operation, error) {
			cancelled, cancelScope = id, scope

			return &operations.Operation{
				ID: id, Owner: tenancy.Of("u1"), State: operations.StateRunning, CancelRequested: true,
			}, nil
		}

		handler := mount(t, svc, tenancy.Of("u1"))

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), nethttp.MethodPost, "/operations/op1/cancel", nethttp.NoBody))

		test.EqOp(t, nethttp.StatusOK, res.Code)
		test.EqOp(t, "op1", cancelled)
		test.EqOp(t, tenancy.Of("u1"), cancelScope)
		test.StrContains(t, res.Body.String(), `"cancelRequested":true`)

		// The read this handler used to make before the write is gone: the
		// scoped one operations.Service.Cancel makes is the same read, and it
		// is made for every caller rather than for this one.
		test.SliceEmpty(t, svc.GetCalls())
	})

	// Cancel is a write reached by a guessed ID, and what stops it being a way
	// to stop other people's work is the scope this handler resolves and hands
	// over. The refusal is the service's, and it reads as absence.
	T.Run("somebody else's operation is refused under the owner it resolved", func(t *testing.T) {
		t.Parallel()

		op := &operations.Operation{ID: "op1", Owner: tenancy.Of("u1"), State: operations.StateRunning}

		svc := serviceReturning(op)

		var cancelScope tenancy.Scope

		svc.CancelFunc = func(_ context.Context, scope tenancy.Scope, id string) (*operations.Operation, error) {
			cancelScope = scope

			if op.Owner != scope {
				return nil, platformerrors.Wrapf(operations.ErrOperationNotFound, "operation %q", id)
			}

			return op, nil
		}

		handler := mount(t, svc, tenancy.Of("u2"))

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), nethttp.MethodPost, "/operations/op1/cancel", nethttp.NoBody))

		test.EqOp(t, nethttp.StatusNotFound, res.Code)
		test.EqOp(t, tenancy.Of("u2"), cancelScope)
	})

	// An owner that cannot be resolved is not an owner of nothing. The write is
	// reached by an ID alone, so a request that establishes nobody must reach
	// the service not at all rather than reach it under the zero scope.
	T.Run("an unresolvable owner cancels nothing", func(t *testing.T) {
		t.Parallel()

		op := &operations.Operation{ID: "op1", Owner: tenancy.Of("u1"), State: operations.StateRunning}

		svc := serviceReturning(op)

		called := false

		svc.CancelFunc = func(context.Context, tenancy.Scope, string) (*operations.Operation, error) {
			called = true

			return nil, nil
		}

		backend := chi.NewBackend(&chi.Config{ServiceName: "operations-test"})
		router := routing.New(backend, encoding.NewServerEncoderDecoder(encoding.ContentTypeJSON))

		handlers, err := New(svc, WithOwnerResolver(resolverFromContext))
		must.NoError(t, err)

		handlers.Mount(router)

		// No owner on the context at all, which is what an unauthenticated
		// request reaching this surface looks like.
		res := httptest.NewRecorder()
		router.Handler().ServeHTTP(res, httptest.NewRequestWithContext(
			t.Context(), nethttp.MethodPost, "/operations/op1/cancel", nethttp.NoBody))

		test.Greater(t, 399, res.Code)
		test.False(t, called)
	})
}

func TestHandlers_list(T *testing.T) {
	T.Parallel()

	T.Run("scopes the listing to the resolved owner", func(t *testing.T) {
		t.Parallel()

		svc := &operationsmock.ServiceMock{}

		var (
			seenScope tenancy.Scope
			seen      *operations.ListScope
		)

		svc.ListFunc = func(
			_ context.Context,
			scope tenancy.Scope,
			listScope *operations.ListScope,
			filter *filtering.QueryFilter,
		) (*filtering.QueryFilteredResult[operations.Operation], error) {
			seenScope, seen = scope, listScope

			return filtering.NewQueryFilteredResult(
				[]*operations.Operation{}, 0, 0,
				func(o *operations.Operation) string { return o.ID }, filter,
			), nil
		}

		handler := mount(t, svc, tenancy.Of("u1"))

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), nethttp.MethodGet, "/operations?kind=export", nethttp.NoBody))

		test.EqOp(t, nethttp.StatusOK, res.Code)
		must.NotNil(t, seen)
		test.EqOp(t, tenancy.Of("u1"), seenScope)
		test.EqOp(t, "export", seen.Kind)
	})

	T.Run("narrows by state", func(t *testing.T) {
		t.Parallel()

		svc := &operationsmock.ServiceMock{}

		var (
			seenScope tenancy.Scope
			seen      *operations.ListScope
		)

		svc.ListFunc = func(
			_ context.Context,
			scope tenancy.Scope,
			listScope *operations.ListScope,
			filter *filtering.QueryFilter,
		) (*filtering.QueryFilteredResult[operations.Operation], error) {
			seenScope, seen = scope, listScope

			return filtering.NewQueryFilteredResult(
				[]*operations.Operation{}, 0, 0,
				func(o *operations.Operation) string { return o.ID }, filter,
			), nil
		}

		handler := mount(t, svc, tenancy.Of("u1"))

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), nethttp.MethodGet, "/operations?state=failed", nethttp.NoBody))

		test.EqOp(t, nethttp.StatusOK, res.Code)
		must.NotNil(t, seen)
		test.EqOp(t, tenancy.Of("u1"), seenScope)
		must.SliceLen(t, 1, seen.States)
		test.EqOp(t, operations.StateFailed, seen.States[0])
	})

	// A state nothing writes would silently match nothing, which reads as "you
	// have no failed operations" rather than as "that is not a state".
	T.Run("rejects a state that is not one", func(t *testing.T) {
		t.Parallel()

		svc := &operationsmock.ServiceMock{}

		called := false

		svc.ListFunc = func(
			context.Context,
			tenancy.Scope,
			*operations.ListScope,
			*filtering.QueryFilter,
		) (*filtering.QueryFilteredResult[operations.Operation], error) {
			called = true

			return nil, nil
		}

		handler := mount(t, svc, tenancy.Of("u1"))

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), nethttp.MethodGet, "/operations?state=nonsense", nethttp.NoBody))

		test.Greater(t, 399, res.Code)
		test.False(t, called)
	})
}

func TestHandlers_Accepted(T *testing.T) {
	T.Parallel()

	handlers, err := New(&operationsmock.ServiceMock{}, WithOwnerResolver(GlobalOwner))
	must.NoError(T, err)

	test.Nil(T, handlers.Accepted(nil))

	acceptance := handlers.Accepted(&operations.Operation{ID: "op1", State: operations.StatePending})

	must.NotNil(T, acceptance)
	test.EqOp(T, "/operations/op1", acceptance.Location)
	test.EqOp(T, "/operations/op1/events", acceptance.Events)

	// The URLs are relative and rooted at the mount point, which is the one
	// thing that stays correct behind every proxy and path rewrite a deployment
	// might put in front of this.
	encoded, err := json.Marshal(acceptance)
	must.NoError(T, err)
	test.StrContains(T, string(encoded), `"location":"/operations/op1"`)
}

func TestHandlers_basePath(T *testing.T) {
	T.Parallel()

	op := &operations.Operation{ID: "op1", Owner: tenancy.Of("u1"), State: operations.StateRunning}

	handler := mount(T, serviceReturning(op), tenancy.Of("u1"), WithBasePath("/v1/jobs"))

	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequestWithContext(T.Context(), nethttp.MethodGet, "/v1/jobs/op1", nethttp.NoBody))

	test.EqOp(T, nethttp.StatusOK, res.Code)

	// Accepted follows the mount point, so a consumer's own 202 keeps pointing
	// at the endpoints that actually exist.
	handlers, err := New(serviceReturning(op),
		WithOwnerResolver(GlobalOwner), WithBasePath("/v1/jobs"))
	must.NoError(T, err)

	test.EqOp(T, "/v1/jobs/op1", handlers.Accepted(op).Location)
}

func TestOperationIDFromPath(T *testing.T) {
	T.Parallel()

	test.EqOp(T, "op1", operationIDFromPath("/operations/op1/events"))
	test.EqOp(T, "op1", operationIDFromPath("/v1/jobs/op1/events"))
	test.EqOp(T, "op1", operationIDFromPath("/operations/op1/events/"))

	// A path with no separator left after the suffix is trimmed is the whole
	// of what remains. It reaches this function only from a mount nothing here
	// registers, and answering with the segment rather than the empty string
	// keeps the failure a not-found on a nonsense id.
	test.EqOp(T, "op1", operationIDFromPath("op1"))
	test.EqOp(T, "", operationIDFromPath(""))
}

func TestHandlers_openAPI(T *testing.T) {
	T.Parallel()

	backend := chi.NewBackend(&chi.Config{ServiceName: "operations-test"})
	router := routing.New(backend, encoding.NewServerEncoderDecoder(encoding.ContentTypeJSON))

	watcher, err := operations.NewWatcher(T.Context(), &operations.WatcherConfig{}, stubClient{}, stubStore{})
	must.NoError(T, err)

	T.Cleanup(func() { _ = watcher.Close() })

	handlers, err := New(&operationsmock.ServiceMock{},
		WithOwnerResolver(GlobalOwner), WithWatcher(watcher))
	must.NoError(T, err)

	handlers.Mount(router)
	must.NoError(T, router.Err())

	spec, err := router.MarshalSpec()
	must.NoError(T, err)

	document := string(spec)

	// The typed routes carry OpenAPI for free.
	test.StrContains(T, document, "/operations/{operationID}")
	test.StrContains(T, document, "/operations/{operationID}/cancel")

	// The stream cannot go through the typed registration, so it is written into
	// the document by hand — and describing it as text/event-stream is the point
	// of doing so, since that is not something a generated client guesses.
	test.StrContains(T, document, "/operations/{operationID}/events")
	test.StrContains(T, document, "text/event-stream")

	// Including the frames that are not snapshots. A client cannot be expected
	// to defend against an event type nothing told it about.
	test.StrContains(T, document, "`"+EventHeartbeat+"` event")
}

// The point of the per-route methods: a consumer mounts the reads and leaves the
// cancellation off, and gets a router that serves the first and 405s the second.
func TestHandlers_selectiveMount(T *testing.T) {
	T.Parallel()

	op := &operations.Operation{ID: "op1", Owner: tenancy.Of("u1"), State: operations.StateRunning}

	backend := chi.NewBackend(&chi.Config{ServiceName: "operations-test"})
	router := routing.New(backend, encoding.NewServerEncoderDecoder(encoding.ContentTypeJSON))

	handlers, err := New(serviceReturning(op), WithOwnerResolver(resolverFromContext))
	must.NoError(T, err)

	getRoute := handlers.MountGet(router)
	handlers.MountList(router)

	must.NoError(T, router.Err())

	// The Route describes what was registered, so a consumer building links or
	// tests off it is pointed at the endpoint that exists.
	must.NotNil(T, getRoute)
	test.EqOp(T, nethttp.MethodGet, getRoute.Method)
	test.StrContains(T, getRoute.Path, "/operations/")

	handler := asOwner(tenancy.Of("u1"), router.Handler())

	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequestWithContext(T.Context(), nethttp.MethodGet, "/operations/op1", nethttp.NoBody))
	test.EqOp(T, nethttp.StatusOK, res.Code)

	// Never mounted, so nothing answers it.
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequestWithContext(T.Context(), nethttp.MethodPost, "/operations/op1/cancel", nethttp.NoBody))
	test.Greater(T, 399, res.Code)
}

// Mount reports every route it registered, and omits the stream when there is no
// Watcher to serve it.
func TestHandlers_mountReportsRoutes(T *testing.T) {
	T.Parallel()

	op := &operations.Operation{ID: "op1", Owner: tenancy.Of("u1"), State: operations.StateRunning}

	backend := chi.NewBackend(&chi.Config{ServiceName: "operations-test"})
	router := routing.New(backend, encoding.NewServerEncoderDecoder(encoding.ContentTypeJSON))

	handlers, err := New(serviceReturning(op), WithOwnerResolver(resolverFromContext))
	must.NoError(T, err)

	test.SliceLen(T, 3, handlers.Mount(router))
	must.NoError(T, router.Err())

	// And with one, the stream is the fourth.
	watched := routing.New(
		chi.NewBackend(&chi.Config{ServiceName: "operations-test"}),
		encoding.NewServerEncoderDecoder(encoding.ContentTypeJSON),
	)

	watcher, err := operations.NewWatcher(T.Context(), &operations.WatcherConfig{}, stubClient{}, stubStore{})
	must.NoError(T, err)

	withWatcher, err := New(serviceReturning(op),
		WithOwnerResolver(resolverFromContext),
		WithWatcher(watcher))
	must.NoError(T, err)

	test.SliceLen(T, 4, withWatcher.Mount(watched))
	must.NoError(T, watched.Err())
}

// Without a Watcher the endpoint is not registered at all: one that accepted a
// connection and then said nothing forever is worse than a 404, because a client
// cannot tell it from an operation that is taking a long time.
func TestHandlers_noWatcherNoStream(T *testing.T) {
	T.Parallel()

	op := &operations.Operation{ID: "op1", Owner: tenancy.Of("u1"), State: operations.StateRunning}
	handler := mount(T, serviceReturning(op), tenancy.Of("u1"))

	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequestWithContext(T.Context(), nethttp.MethodGet, "/operations/op1/events", nethttp.NoBody))

	test.EqOp(T, nethttp.StatusNotFound, res.Code)
}

func TestHandlers_stream(T *testing.T) {
	T.Parallel()

	T.Run("streams snapshots and ends after the terminal one", func(t *testing.T) {
		t.Parallel()

		store := newStreamingStore("op1", tenancy.Of("u1"))

		watcher, err := operations.NewWatcher(t.Context(), &operations.WatcherConfig{
			Poll:            primitivesconfig.Duration(100 * time.Millisecond),
			MinReadInterval: primitivesconfig.Duration(time.Millisecond),
		}, stubClient{}, store)
		must.NoError(t, err)

		t.Cleanup(func() { _ = watcher.Close() })

		go func() { _ = watcher.Run(t.Context()) }()

		svc := &operationsmock.ServiceMock{}
		svc.GetFunc = store.serviceGet

		handler := mount(t, svc, tenancy.Of("u1"), WithWatcher(watcher))

		go func() {
			time.Sleep(150 * time.Millisecond)
			store.finish()
		}()

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), nethttp.MethodGet, "/operations/op1/events", nethttp.NoBody))

		body := res.Body.String()

		test.StrContains(t, res.Header().Get("Content-Type"), "text/event-stream")
		test.StrContains(t, body, "event: "+EventOperation)
		test.StrContains(t, body, `"state":"succeeded"`)
		test.StrContains(t, body, `"done":true`)
	})

	// The acceptance the heartbeat exists for: an operation that reports nothing
	// for longer than the interval still produces bytes, and the terminal
	// snapshot still arrives on the same connection afterwards.
	T.Run("keeps a quiet stream warm and still delivers the terminal snapshot", func(t *testing.T) {
		t.Parallel()

		store := newStreamingStore("op1", tenancy.Of("u1"))

		watcher, err := operations.NewWatcher(t.Context(), &operations.WatcherConfig{
			Poll:            primitivesconfig.Duration(100 * time.Millisecond),
			MinReadInterval: primitivesconfig.Duration(time.Millisecond),
		}, stubClient{}, store)
		must.NoError(t, err)

		t.Cleanup(func() { _ = watcher.Close() })

		go func() { _ = watcher.Run(t.Context()) }()

		svc := &operationsmock.ServiceMock{}
		svc.GetFunc = store.serviceGet

		// Nothing changes about the operation for ten heartbeats' worth of time,
		// which is the two minutes of silence in miniature.
		handler := mount(t, svc, tenancy.Of("u1"),
			WithWatcher(watcher),
			WithHeartbeatInterval(20*time.Millisecond))

		go func() {
			time.Sleep(250 * time.Millisecond)
			store.finish()
		}()

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), nethttp.MethodGet, "/operations/op1/events", nethttp.NoBody))

		body := res.Body.String()

		test.StrContains(t, body, "event: "+EventHeartbeat)
		test.Greater(t, 1, strings.Count(body, "event: "+EventHeartbeat))

		// And the stream still ends where it always did.
		test.StrContains(t, body, "event: "+EventOperation)
		test.StrContains(t, body, `"done":true`)
	})

	// The reconnection hint goes out with the headers, before any event, because
	// the streams that most need it are the ones that have received none.
	T.Run("opens with the reconnect delay it was given", func(t *testing.T) {
		t.Parallel()

		store := newStreamingStore("op1", tenancy.Of("u1"))

		watcher, err := operations.NewWatcher(t.Context(), &operations.WatcherConfig{
			Poll:            primitivesconfig.Duration(100 * time.Millisecond),
			MinReadInterval: primitivesconfig.Duration(time.Millisecond),
		}, stubClient{}, store)
		must.NoError(t, err)

		t.Cleanup(func() { _ = watcher.Close() })

		go func() { _ = watcher.Run(t.Context()) }()

		svc := &operationsmock.ServiceMock{}
		svc.GetFunc = store.serviceGet

		delay, err := sse.NewReconnectDelay(15 * time.Second)
		must.NoError(t, err)

		handler := mount(t, svc, tenancy.Of("u1"), WithWatcher(watcher), WithReconnectDelay(delay))

		go func() {
			time.Sleep(50 * time.Millisecond)
			store.finish()
		}()

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), nethttp.MethodGet, "/operations/op1/events", nethttp.NoBody))

		test.StrHasPrefix(t, "retry: 15000", res.Body.String())
	})

	// The scoped read Watch itself makes, made before the upgrade so a refusal
	// is an ordinary status rather than a stream that opens and immediately
	// closes. Nothing here compares an owner: the read either finds the row in
	// this scope or it does not.
	T.Run("refuses somebody else's operation before upgrading", func(t *testing.T) {
		t.Parallel()

		store := newStreamingStore("op1", tenancy.Of("u1"))

		watcher, err := operations.NewWatcher(t.Context(), &operations.WatcherConfig{}, stubClient{}, store)
		must.NoError(t, err)

		t.Cleanup(func() { _ = watcher.Close() })

		svc := &operationsmock.ServiceMock{}
		svc.GetFunc = store.serviceGet

		handler := mount(t, svc, tenancy.Of("u2"), WithWatcher(watcher))

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), nethttp.MethodGet, "/operations/op1/events", nethttp.NoBody))

		test.EqOp(t, nethttp.StatusNotFound, res.Code)
		test.StrContains(t, res.Header().Get("Content-Type"), "application/json")
	})
}
