package service

import (
	"context"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	oauth2serverstorecfg "github.com/primandproper/platform-go/v15/authentication/oauth2serverstore/config"
	passwordresetcfg "github.com/primandproper/platform-go/v15/authentication/passwordreset/config"
	signincfg "github.com/primandproper/platform-go/v15/authentication/signin/config"
	webauthnsessionscfg "github.com/primandproper/platform-go/v15/authentication/webauthnsessions/config"
	"github.com/primandproper/platform-go/v15/identity"
	identitycfg "github.com/primandproper/platform-go/v15/identity/config"
	"github.com/primandproper/platform-go/v15/operations"
	operationscfg "github.com/primandproper/platform-go/v15/operations/config"
	"github.com/primandproper/platform-go/v15/outbox"
	outboxcfg "github.com/primandproper/platform-go/v15/outbox/config"
	"github.com/primandproper/platform-go/v15/saga"
	sagacfg "github.com/primandproper/platform-go/v15/saga/config"

	"github.com/primandproper/primitives-go/v3/authentication/oauth2server"
	"github.com/primandproper/primitives-go/v3/authentication/tokens"
	"github.com/primandproper/primitives-go/v3/authentication/webauthn"
	cachecfg "github.com/primandproper/primitives-go/v3/cache/config"
	"github.com/primandproper/primitives-go/v3/config"
	"github.com/primandproper/primitives-go/v3/config/injection"
	"github.com/primandproper/primitives-go/v3/cryptography/encryption"
	"github.com/primandproper/primitives-go/v3/cryptography/encryption/aes"
	"github.com/primandproper/primitives-go/v3/database"
	databasecfg "github.com/primandproper/primitives-go/v3/database/config"
	messagequeuecfg "github.com/primandproper/primitives-go/v3/messagequeue/config"
	"github.com/primandproper/primitives-go/v3/observability/logging"
	"github.com/primandproper/primitives-go/v3/observability/metrics"
	"github.com/primandproper/primitives-go/v3/observability/profiling"
	"github.com/primandproper/primitives-go/v3/observability/tracing"

	"github.com/samber/do/v2"
	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
)

// provided returns the set of service names i can build.
func provided(i do.Injector) map[string]bool {
	services := i.ListProvidedServices()

	names := map[string]bool{}
	for idx := range services {
		names[services[idx].Service] = true
	}

	return names
}

// invoked returns the set of service names something has actually built,
// which is how a registration that resolves a dependency is told apart from one
// that quietly builds its own.
func invoked(i do.Injector) map[string]bool {
	services := i.ListInvokedServices()

	names := map[string]bool{}
	for idx := range services {
		names[services[idx].Service] = true
	}

	return names
}

// refusingAuthenticator is an oauth2server.SubjectAuthenticator that identifies
// nobody. The server needs one registered to build, and no test here reaches a
// login.
type refusingAuthenticator struct{}

func (refusingAuthenticator) AuthenticateSubject(context.Context, *http.Request) (*oauth2server.Subject, error) {
	return nil, oauth2server.ErrLoginFailed
}

// newInjector registers cfg against a fresh injector, along with the
// context.Context every constructor takes and Register deliberately does not
// invent.
//
// The key material no config carries comes with it: a keyset for the Tokens
// block, and a ring for the Cookies block when no Encryption block builds one.
func newInjector(t *testing.T, cfg *Config) do.Injector {
	t.Helper()

	i := do.New()
	do.ProvideValue[context.Context](i, t.Context())
	Register(i, cfg)

	key := []byte("a-signing-key-for-service-tests!")
	do.ProvideValue(i, tokens.Keyset{testKeyID: key})

	if cfg.Encryption == nil {
		cipher, err := aes.NewCipher(key)
		must.NoError(t, err)

		ring, err := encryption.NewKeyring(testKeyID, []encryption.RingKey{{ID: testKeyID, Cipher: cipher}})
		must.NoError(t, err)

		do.ProvideValue[encryption.EncryptorDecryptor](i, ring)
	}

	return i
}

// testKeyID names the one key newInjector registers.
const testKeyID = "k1"

func TestRegister(T *testing.T) {
	T.Parallel()

	T.Run("a service configuring nothing is made of nothing but observability", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{Name: "example"}
		must.NoError(t, cfg.ValidateWithContext(t.Context()))

		i := newInjector(t, cfg)

		// The four pillars build regardless, each as its own noop.
		logger, err := do.Invoke[logging.Logger](i)
		must.NoError(t, err)
		test.NotNil(t, logger)

		tracerProvider, err := do.Invoke[tracing.Provider](i)
		must.NoError(t, err)
		test.NotNil(t, tracerProvider)

		metricsProvider, err := do.Invoke[metrics.Provider](i)
		must.NoError(t, err)
		test.NotNil(t, metricsProvider)

		profiler, err := do.Invoke[profiling.Provider](i)
		must.NoError(t, err)
		test.NotNil(t, profiler)

		// Everything else reports absent rather than handing back something
		// that looks configured.
		client, err := injection.InvokeOptional[database.Client](i)
		must.NoError(t, err)
		test.Nil(t, client)

		writer, err := injection.InvokeOptional[*outbox.Writer](i)
		must.NoError(t, err)
		test.Nil(t, writer)
	})

	T.Run("records what it registered, and not what the caller registered first", func(t *testing.T) {
		t.Parallel()

		// The set New builds. What is in it is what a boot proves buildable;
		// what is out of it is what a boot leaves alone, and the caller's own
		// types are out — an application registers them for its own reasons and
		// decides for itself when they are built.
		cfg := &Config{Name: "example", Identity: &identitycfg.Config{TablePrefix: storePrefix}}
		must.NoError(t, cfg.ValidateWithContext(t.Context()))

		i := newInjector(t, cfg)

		registered, err := do.Invoke[registrations](i)
		must.NoError(t, err)

		test.SliceContains(t, registered.names, do.NameOf[identity.Store]())
		test.SliceContains(t, registered.names, do.NameOf[*Config]())
		test.SliceNotContains(t, registered.names, do.NameOf[context.Context]())

		// do lists a scope's services in map order, so the sort is what keeps a
		// misconfigured service reporting the same failure on every restart.
		test.True(t, slices.IsSorted(registered.names))
	})

	T.Run("registers the config it was given", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{Name: "example"}
		i := newInjector(t, cfg)

		got, err := do.Invoke[*Config](i)
		must.NoError(t, err)
		test.EqOp(t, cfg, got)
	})

	T.Run("builds a subsystem the config names", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "test.db")
		cfg := &Config{
			Name: "example",
			Database: &databasecfg.Config{
				Provider:        databasecfg.ProviderSQLite,
				ReadConnection:  databasecfg.ConnectionDetails{Database: path},
				WriteConnection: databasecfg.ConnectionDetails{Database: path},
			},
		}
		must.NoError(t, cfg.ValidateWithContext(t.Context()))

		i := newInjector(t, cfg)

		client, err := do.Invoke[database.Client](i)
		must.NoError(t, err)
		test.NotNil(t, client)
	})

	T.Run("the outbox writer takes the options the application registered", func(t *testing.T) {
		t.Parallel()

		// do refuses a second *outbox.Writer provider, so an application whose
		// writer needs an option contributes it here or not at all. A notify
		// channel on SQLite is refused by the leaf package, which is what
		// proves the option reached the Writer this Config built.
		path := filepath.Join(t.TempDir(), "test.db")
		cfg := &Config{
			Name: "example",
			Database: &databasecfg.Config{
				Provider:        databasecfg.ProviderSQLite,
				ReadConnection:  databasecfg.ConnectionDetails{Database: path},
				WriteConnection: databasecfg.ConnectionDetails{Database: path},
			},
			Outbox: &outboxcfg.Config{
				Queue: messagequeuecfg.MessageQueueConfig{Provider: messagequeuecfg.ProviderNoop},
			},
		}
		must.NoError(t, cfg.ValidateWithContext(t.Context()))

		i := newInjector(t, cfg)
		do.ProvideValue(i, outboxcfg.WriterOptions{outbox.WithWriterNotifyChannel("outbox")})

		_, err := do.Invoke[*outbox.Writer](i)
		test.ErrorIs(t, err, outbox.ErrNotifyUnsupported)
	})

	T.Run("every sub-config field registers something", func(t *testing.T) {
		t.Parallel()

		// The guard against a field being added to Config and never wired into
		// Register: setting one field, and nothing else, has to widen what the
		// injector can build.
		baseline := provided(newInjector(t, &Config{Name: "example"}))

		for _, name := range subConfigFields(t) {
			t.Run(name, func(t *testing.T) {
				t.Parallel()

				cfg := &Config{Name: "example"}
				field := reflect.ValueOf(cfg).Elem().FieldByName(name)
				field.Set(reflect.New(field.Type().Elem()))

				var added []string
				for svc := range provided(newInjector(t, cfg)) {
					if !baseline[svc] {
						added = append(added, svc)
					}
				}

				test.SliceNotEmpty(t, added, test.Sprintf("%s is a sub-config Register never reads", name))
			})
		}
	})

	T.Run("an operations config registers every loop its own settings configure", func(t *testing.T) {
		t.Parallel()

		// OPERATIONS_WATCHER_* is parsed, defaulted and validated like every
		// other knob on this config, so it has to reach something a process
		// runs. The five registrations are one tier rather than five
		// independently switchable pieces of one, and the watcher is the one
		// this walk used to leave out — an operator who tuned the poll interval
		// got a loop nothing started and no error saying so.
		names := provided(newInjector(t, &Config{Name: "example", Operations: &operationscfg.Config{}}))

		for _, svc := range []string{
			do.NameOf[operations.Store](),
			operationscfg.QueueKey,
			do.NameOf[operations.Service](),
			do.NameOf[*operations.Worker](),
			do.NameOf[*operations.Watcher](),
			operationscfg.JobsKey,
		} {
			test.MapContainsKey(t, names, svc)
		}
	})

	T.Run("every store that owns a reaper registers its jobs", func(t *testing.T) {
		t.Parallel()

		// Registered by the same walk that registers the store, so that the
		// reaper is scheduled because the store was configured, and not because
		// somebody remembered it was there.
		for key, cfg := range map[string]*Config{
			operationscfg.JobsKey:        {Operations: &operationscfg.Config{}},
			sagacfg.JobsKey:              {Saga: &sagacfg.Config{}},
			passwordresetcfg.JobsKey:     {PasswordReset: &passwordresetcfg.Config{}},
			oauth2serverstorecfg.JobsKey: {OAuth2Server: &oauth2serverstorecfg.Config{}},
			signincfg.JobsKey:            {SignIn: &signincfg.Config{DefaultOwnerRoles: []string{"owner"}}},
		} {
			cfg.Name = "example"
			test.MapContainsKey(t, provided(newInjector(t, cfg)), key)
		}
	})

	T.Run("the webauthn relying party is built over the registered ceremony store", func(t *testing.T) {
		t.Parallel()

		// The load-bearing property of the webauthn block, and the one no
		// count of registrations can see. Both halves of the split provide
		// webauthn.SessionStore under one key, so a walk that registered this
		// module's store and this module's relying party would leave the
		// container holding two — the registered one and the one the relying
		// party built privately — with only the second in the ceremonies. Under
		// the cache provider that is a challenge saved into one store and looked
		// for in another, which is a fraction of logins failing on a fleet and
		// nothing at all failing on a laptop.
		//
		// Invoking the store is the evidence: the relying party resolved it
		// rather than building one, so it shows up as invoked without anything
		// in this test asking for it.
		ceremonyTimeout := time.Minute
		cfg := &Config{
			Name: "example",
			WebAuthn: &webauthnsessionscfg.Config{
				Provider: webauthnsessionscfg.ProviderCache,
				RelyingParty: webauthn.Config{
					RPID:            "localhost",
					RPDisplayName:   "Example",
					RPOrigins:       []string{"http://localhost:8080"},
					CeremonyTimeout: config.Duration(ceremonyTimeout),
				},
				Cache: cachecfg.Config{Provider: cachecfg.ProviderMemory},
			},
		}
		must.NoError(t, cfg.ValidateWithContext(t.Context()))

		i := newInjector(t, cfg)

		relyingParty, err := do.Invoke[*webauthn.RelyingParty](i)
		must.NoError(t, err)
		must.NotNil(t, relyingParty)

		test.MapContainsKey(t, invoked(i), do.NameOf[webauthn.SessionStore]())
	})

	T.Run("the oauth2 server is built over the registered store", func(t *testing.T) {
		t.Parallel()

		// The webauthn subtest's property, a second time, for the second half of
		// the authentication split. The two stores provide one key here too, and
		// a server issuing authorization codes against a store nothing else can
		// read is the same failure wearing a different name.
		cfg := &Config{
			Name: "example",
			OAuth2Server: &oauth2serverstorecfg.Config{
				Provider: oauth2serverstorecfg.ProviderMemory,
				Issuer:   "https://example.com",
			},
		}
		must.NoError(t, cfg.ValidateWithContext(t.Context()))

		i := newInjector(t, cfg)
		// The application's, always: how a deployment identifies a human is not
		// something an environment variable says.
		do.ProvideValue[oauth2server.SubjectAuthenticator](i, refusingAuthenticator{})

		server, err := do.Invoke[*oauth2server.Server](i)
		must.NoError(t, err)
		must.NotNil(t, server)

		test.MapContainsKey(t, invoked(i), do.NameOf[oauth2server.Store]())
	})

	T.Run("the saga outbox publisher needs both ends configured", func(t *testing.T) {
		t.Parallel()

		// saga.NewOutboxPublisher is the seam between two packages, so it is
		// registered only when the config names both of them. With a saga and
		// no outbox the application says what publishes its events.
		publisher := do.NameOf[saga.EventPublisher]()

		sagaOnly := provided(newInjector(t, &Config{Name: "example", Saga: &sagacfg.Config{}}))
		test.MapNotContainsKey(t, sagaOnly, publisher)

		both := provided(newInjector(t, &Config{Name: "example", Saga: &sagacfg.Config{}, Outbox: &outboxcfg.Config{}}))
		test.MapContainsKey(t, both, publisher)
	})
}
