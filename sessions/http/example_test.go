package http_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/primandproper/platform-go/v15/sessions"
	sessionscache "github.com/primandproper/platform-go/v15/sessions/cache"
	sessionshttp "github.com/primandproper/platform-go/v15/sessions/http"

	"github.com/primandproper/primitives-go/v3/cache/memory"
	"github.com/primandproper/primitives-go/v3/config"
	"github.com/primandproper/primitives-go/v3/cookies"
	"github.com/primandproper/primitives-go/v3/cryptography/encryption"
	"github.com/primandproper/primitives-go/v3/cryptography/encryption/aes"
)

// Principal is what a session carries.
type Principal struct {
	UserID string
}

// newManager wires a store to a cookie manager. Production reads the cookie
// keys out of secrets rather than spelling them out.
func newManager() *sessionshttp.Manager[Principal] {
	c, err := memory.NewInMemoryCache[sessions.Record[Principal]](time.Hour)
	if err != nil {
		panic(err)
	}

	backend, err := sessionscache.NewBackend(c)
	if err != nil {
		panic(err)
	}

	store, err := sessions.NewStore(backend)
	if err != nil {
		panic(err)
	}

	cipher, err := aes.NewCipher([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		panic(err)
	}

	ring, err := encryption.NewKeyring("k1", []encryption.RingKey{{ID: "k1", Cipher: cipher}})
	if err != nil {
		panic(err)
	}

	cookieManager, err := cookies.NewManager(&cookies.Config{Lifetime: config.Duration(24 * time.Hour)}, ring)
	if err != nil {
		panic(err)
	}

	manager, err := sessionshttp.NewManager(store, cookieManager)
	if err != nil {
		panic(err)
	}

	return manager
}

// The middleware attaches a session when there is one and decides nothing
// else — handlers ask, and answer for themselves.
func Example() {
	manager := newManager()

	handler := manager.Middleware()(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		session, ok := sessionshttp.SessionFromContext[Principal](req.Context())
		if !ok {
			res.WriteHeader(http.StatusUnauthorized)

			return
		}

		fmt.Fprintf(res, "hello %s", session.Data.UserID)
	}))

	// An anonymous request.
	anonymous := httptest.NewRecorder()
	handler.ServeHTTP(anonymous, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody))
	fmt.Println("anonymous:", anonymous.Code)

	// Sign in, then repeat the request with the cookie the sign-in set.
	signIn := httptest.NewRecorder()
	if _, err := manager.Issue(context.Background(), signIn, &Principal{UserID: "u_123"}); err != nil {
		panic(err)
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
	for _, cookie := range signIn.Result().Cookies() {
		req.AddCookie(cookie)
	}

	authenticated := httptest.NewRecorder()
	handler.ServeHTTP(authenticated, req)
	fmt.Println("authenticated:", authenticated.Body.String())

	// Output:
	// anonymous: 401
	// authenticated: hello u_123
}
