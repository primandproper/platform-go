package signincfg

import (
	"context"
	"maps"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/primandproper/platform-go/v15/authentication/signin"
	signingrpc "github.com/primandproper/platform-go/v15/authentication/signin/grpc"
	"github.com/primandproper/platform-go/v15/authentication/signin/signinpb"
	"github.com/primandproper/platform-go/v15/callers"
	"github.com/primandproper/platform-go/v15/identity"
	identitymock "github.com/primandproper/platform-go/v15/identity/mock"

	"github.com/primandproper/primitives-go/v3/authentication/argon2"
	"github.com/primandproper/primitives-go/v3/config"
	"github.com/primandproper/primitives-go/v3/database"
	databasecfg "github.com/primandproper/primitives-go/v3/database/config"
	"github.com/primandproper/primitives-go/v3/errors"
	"github.com/primandproper/primitives-go/v3/pointer"
	"github.com/primandproper/primitives-go/v3/tenancy"

	"github.com/caarlos0/env/v11"
	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// testDBClient is a SQLite database nothing has migrated. The doors these
// tests knock on refuse before they read a table, or are asserted only not to
// refuse as unconfigured.
func testDBClient(t *testing.T) database.Client {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.db")
	client, err := databasecfg.NewDatabase(t.Context(), &databasecfg.Config{
		Provider:        databasecfg.ProviderSQLite,
		ReadConnection:  databasecfg.ConnectionDetails{Database: path},
		WriteConnection: databasecfg.ConnectionDetails{Database: path},
	}, nil)
	must.NoError(t, err)

	return client
}

// ownerRoles are the default owner roles every config here names, since a
// config naming none is refused.
var ownerRoles = []string{"owner"}

// stubIssuer mints a token nobody reads.
type stubIssuer struct{}

func (stubIssuer) IssueToken(context.Context, string, time.Duration, map[string]any) (tokenStr, jti string, err error) {
	return "token", "jti", nil
}

// discardingMailer delivers nothing.
type discardingMailer struct{}

func (discardingMailer) SendMagicLink(context.Context, *signin.MagicLinkMail) error { return nil }

func (discardingMailer) SendHandleReminder(context.Context, *signin.HandleReminderMail) error {
	return nil
}

// stubRegistrar is a registrar these tests attach and never reach.
type stubRegistrar struct{ signin.Registrar }

// everyBlock is a config with the opt-in door switched on as well, and with
// the sweepers off so no test leaves a goroutine reading an unmigrated table.
func everyBlock() *Config {
	return &Config{
		DefaultOwnerRoles: ownerRoles,
		RefreshTokens:     RefreshTokensConfig{TablePrefix: "app", SweepInterval: pointer.To(config.Duration(0))},
		MagicLinks: &MagicLinksConfig{
			TablePrefix:   "app",
			SweepInterval: pointer.To(config.Duration(0)),
			RequestFloor:  config.Duration(time.Millisecond),
		},
		RecoveryCodes: RecoveryCodesConfig{TablePrefix: "app"},
		Registration:  RegistrationConfig{VerificationLinkTTL: config.Duration(time.Hour)},
	}
}

func TestConfig_ValidateWithContext(T *testing.T) {
	T.Parallel()

	T.Run("refuses a config naming no default owner roles", func(t *testing.T) {
		t.Parallel()

		err := (&Config{}).ValidateWithContext(t.Context())
		must.Error(t, err)
		test.StrContains(t, err.Error(), "defaultOwnerRoles")

		test.Error(t, (&Config{DefaultOwnerRoles: []string{"owner", ""}}).ValidateWithContext(t.Context()))
	})

	T.Run("accepts a minimal config and a filled one", func(t *testing.T) {
		t.Parallel()

		test.NoError(t, (&Config{DefaultOwnerRoles: ownerRoles}).ValidateWithContext(t.Context()))

		cfg := everyBlock()
		cfg.SecondFactor = SecondFactorRequired
		cfg.TOTPIssuer = "Example"
		cfg.AdminServiceRoles = []string{"service_admin"}
		test.NoError(t, cfg.ValidateWithContext(t.Context()))
	})

	T.Run("defaults an unset sweep interval and leaves a zero one", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{
			DefaultOwnerRoles: ownerRoles,
			MagicLinks:        &MagicLinksConfig{TablePrefix: "app", SweepInterval: pointer.To(config.Duration(0))},
		}
		must.NoError(t, cfg.ValidateWithContext(t.Context()))

		test.EqOp(t, DefaultSweepInterval, pointer.Dereference(cfg.RefreshTokens.SweepInterval).Duration())
		test.EqOp(t, time.Duration(0), pointer.Dereference(cfg.MagicLinks.SweepInterval).Duration())
	})

	T.Run("refuses an unknown second factor policy", func(t *testing.T) {
		t.Parallel()

		err := (&Config{DefaultOwnerRoles: ownerRoles, SecondFactor: "sometimes"}).ValidateWithContext(t.Context())
		must.Error(t, err)
		test.StrContains(t, err.Error(), SecondFactorRequired)
	})

	T.Run("refuses a negative lifetime", func(t *testing.T) {
		t.Parallel()

		test.Error(t, (&Config{DefaultOwnerRoles: ownerRoles, TokenTTL: config.Duration(-time.Second)}).ValidateWithContext(t.Context()))
		test.Error(t, (&Config{DefaultOwnerRoles: ownerRoles, ImpersonationTokenTTL: config.Duration(-time.Second)}).ValidateWithContext(t.Context()))
		test.Error(t, (&Config{
			DefaultOwnerRoles: ownerRoles,
			RefreshTokens:     RefreshTokensConfig{TablePrefix: "app", AdminTTL: config.Duration(-time.Second)},
		}).ValidateWithContext(t.Context()))
		test.Error(t, (&Config{
			DefaultOwnerRoles: ownerRoles,
			Registration:      RegistrationConfig{VerificationLinkTTL: config.Duration(-time.Second)},
		}).ValidateWithContext(t.Context()))
	})

	T.Run("refuses a negative floor, count or sweep interval", func(t *testing.T) {
		t.Parallel()

		test.Error(t, (&Config{
			DefaultOwnerRoles: ownerRoles,
			MagicLinks:        &MagicLinksConfig{TablePrefix: "app", RequestFloor: config.Duration(-time.Second)},
		}).ValidateWithContext(t.Context()))
		test.Error(t, (&Config{DefaultOwnerRoles: ownerRoles, HandleReminderFloor: config.Duration(-time.Second)}).ValidateWithContext(t.Context()))
		test.Error(t, (&Config{
			DefaultOwnerRoles: ownerRoles,
			RecoveryCodes:     RecoveryCodesConfig{TablePrefix: "app", Count: -1},
		}).ValidateWithContext(t.Context()))
		test.Error(t, (&Config{
			DefaultOwnerRoles: ownerRoles,
			RefreshTokens:     RefreshTokensConfig{TablePrefix: "app", SweepInterval: pointer.To(config.Duration(-time.Second))},
		}).ValidateWithContext(t.Context()))
	})

	T.Run("refuses a prefix that cannot render, in each store's block", func(t *testing.T) {
		t.Parallel()

		const bad = "ends_in_"

		test.Error(t, (&Config{DefaultOwnerRoles: ownerRoles, RefreshTokens: RefreshTokensConfig{TablePrefix: bad}}).ValidateWithContext(t.Context()))
		test.Error(t, (&Config{DefaultOwnerRoles: ownerRoles, MagicLinks: &MagicLinksConfig{TablePrefix: bad}}).ValidateWithContext(t.Context()))
		test.Error(t, (&Config{DefaultOwnerRoles: ownerRoles, RecoveryCodes: RecoveryCodesConfig{TablePrefix: bad}}).ValidateWithContext(t.Context()))
	})
}

// TestConfig_FromTheEnvironment is what an environment alone configures: the
// always-on stores and open registration with no variable set, the magic link
// door only when its block names something, and registration closed only when
// it is disabled by name.
func TestConfig_FromTheEnvironment(T *testing.T) {
	T.Parallel()

	parse := func(t *testing.T, environment map[string]string) *Config {
		t.Helper()

		// The one variable every environment must set, unless the case is
		// about it.
		if _, ok := environment["DEFAULT_OWNER_ROLES"]; !ok {
			environment = maps.Clone(environment)
			environment["DEFAULT_OWNER_ROLES"] = "owner"
		}

		cfg := &Config{}
		must.NoError(t, env.ParseWithOptions(cfg, env.Options{Environment: environment}))
		must.NotNil(t, cfg.MagicLinks, must.Sprint("env:\",init\" should allocate the magic links block"))
		must.NoError(t, cfg.ValidateWithContext(t.Context()))

		return cfg
	}

	T.Run("an empty environment leaves registration open and magic links off", func(t *testing.T) {
		t.Parallel()

		cfg := parse(t, map[string]string{})
		test.Nil(t, cfg.MagicLinks)
		test.False(t, cfg.Registration.Disabled)
		test.EqOp(t, DefaultSweepInterval, pointer.Dereference(cfg.RefreshTokens.SweepInterval).Duration())
	})

	T.Run("the default owner roles are a list", func(t *testing.T) {
		t.Parallel()

		cfg := parse(t, map[string]string{"DEFAULT_OWNER_ROLES": "owner,billing_admin"})
		test.Eq(t, []string{"owner", "billing_admin"}, cfg.DefaultOwnerRoles)
	})

	T.Run("naming anything in the magic links block switches that door on", func(t *testing.T) {
		t.Parallel()

		cfg := parse(t, map[string]string{
			"MAGIC_LINKS_TABLE_PREFIX":                "app",
			"REFRESH_TOKENS_TABLE_PREFIX":             "app",
			"REGISTRATION_VERIFICATION_LINK_TTL":      "24h",
			"TOTP_ISSUER":                             "Example",
			"ADMIN_SERVICE_ROLES":                     "service_admin,operator",
			"REFRESH_TOKENS_REFUSE_SUPERSEDED_TOKENS": "true",
			"IMPERSONATION_TOKEN_TTL":                 "5m",
		})

		must.NotNil(t, cfg.MagicLinks)
		test.EqOp(t, "app", cfg.MagicLinks.TablePrefix)
		test.EqOp(t, "app", cfg.RefreshTokens.TablePrefix)
		test.EqOp(t, 24*time.Hour, cfg.Registration.VerificationLinkTTL.Duration())
		test.EqOp(t, "Example", cfg.TOTPIssuer)
		test.Eq(t, []string{"service_admin", "operator"}, cfg.AdminServiceRoles)
		test.True(t, cfg.RefreshTokens.RefuseSupersededTokens)
		test.EqOp(t, 5*time.Minute, cfg.ImpersonationTokenTTL.Duration())
	})

	T.Run("registration is closed by name", func(t *testing.T) {
		t.Parallel()

		cfg := parse(t, map[string]string{"REGISTRATION_DISABLED": "true"})
		test.True(t, cfg.Registration.Disabled)
	})

	T.Run("the sign-up door is closed on the wire by name", func(t *testing.T) {
		t.Parallel()

		cfg := parse(t, map[string]string{"REGISTRATION_CLOSED": "true"})
		test.True(t, cfg.Registration.Closed)
		test.False(t, cfg.Registration.Disabled)
	})
}

// TestConfig_ServerOptions pins what the registration block does to the wire:
// open unless the block says otherwise, and closed — with the refusal a client
// can tell from a broken server — by either Closed or Disabled.
func TestConfig_ServerOptions(T *testing.T) {
	T.Parallel()

	nobody := func(context.Context) (callers.Principal, bool) { return nil, false }

	register := func(t *testing.T, registration RegistrationConfig) error {
		t.Helper()

		cfg := &Config{
			DefaultOwnerRoles: ownerRoles,
			RefreshTokens:     RefreshTokensConfig{SweepInterval: pointer.To(config.Duration(0))},
			Registration:      registration,
		}

		svc, err := NewService(t.Context(), cfg, testDBClient(t), &identitymock.StoreMock{},
			newArgon2(t), stubIssuer{}, WithRegistrar(stubRegistrar{}))
		must.NoError(t, err)

		srv, err := signingrpc.NewServer(svc, nobody, cfg.ServerOptions()...)
		must.NoError(t, err)

		_, err = srv.Register(t.Context(), &signinpb.RegisterRequest{})

		return err
	}

	T.Run("an unset block leaves the door open", func(t *testing.T) {
		t.Parallel()

		err := register(t, RegistrationConfig{})
		must.Error(t, err)
		test.NotEqOp(t, codes.Unimplemented, status.Code(err))
	})

	for name, registration := range map[string]RegistrationConfig{
		"closed":   {Closed: true},
		"disabled": {Disabled: true},
	} {
		T.Run("a "+name+" block closes the door", func(t *testing.T) {
			t.Parallel()

			err := register(t, registration)
			test.ErrorIs(t, err, signin.ErrRegistrationClosed)
			test.EqOp(t, codes.Unimplemented, status.Code(err))
		})
	}
}

func TestNewService(T *testing.T) {
	T.Parallel()

	build := func(t *testing.T, cfg *Config, opts ...Option) (*signin.Service, error) {
		t.Helper()

		return NewService(t.Context(), cfg, testDBClient(t), &identitymock.StoreMock{},
			newArgon2(t), stubIssuer{}, append([]Option{WithRegistrar(stubRegistrar{})}, opts...)...)
	}

	// noSweepers is the zero config with the refresh token sweeper off, so no
	// test leaves a goroutine reading an unmigrated table.
	noSweepers := func() *Config {
		return &Config{DefaultOwnerRoles: ownerRoles, RefreshTokens: RefreshTokensConfig{SweepInterval: pointer.To(config.Duration(0))}}
	}

	scope := tenancy.Of("tenant")

	T.Run("a zero config switches everything on but magic links", func(t *testing.T) {
		t.Parallel()

		svc, err := build(t, noSweepers())
		must.NoError(t, err)

		// Each always-on door gets past its configuration check to the
		// argument check behind it, or to the table nobody migrated.
		test.ErrorIs(t, svc.SignOut(t.Context(), scope, ""), signin.ErrEmptyRefreshToken)

		_, err = svc.RecoveryCodesRemaining(t.Context(), scope, "user")
		must.Error(t, err)
		test.False(t, errors.Is(err, signin.ErrRecoveryCodesNotConfigured))

		_, err = svc.Register(t.Context(), scope, &signin.Registration{User: &identity.User{}})
		must.Error(t, err)
		test.False(t, errors.Is(err, signin.ErrRegistrationNotConfigured))

		test.ErrorIs(t, svc.RequestMagicLink(t.Context(), scope, ""), signin.ErrMagicLinksNotConfigured)
	})

	// The handle reminder door has no block, so the mailer is the switch.
	T.Run("a handle reminder mailer switches its door on", func(t *testing.T) {
		t.Parallel()

		cfg := noSweepers()
		cfg.HandleReminderFloor = config.Duration(time.Millisecond)

		off, err := build(t, cfg)
		must.NoError(t, err)
		test.ErrorIs(t, off.RequestHandleReminder(t.Context(), scope, ""), signin.ErrHandleRemindersNotConfigured)

		on, err := build(t, cfg, WithHandleReminderMailer(discardingMailer{}))
		must.NoError(t, err)
		test.ErrorIs(t, on.RequestHandleReminder(t.Context(), scope, ""), signin.ErrEmptyHandle)
	})

	T.Run("a present magic links block switches its door on", func(t *testing.T) {
		t.Parallel()

		svc, err := build(t, everyBlock(), WithMagicLinkMailer(discardingMailer{}))
		must.NoError(t, err)

		test.ErrorIs(t, svc.RequestMagicLink(t.Context(), scope, ""), signin.ErrEmptyHandle)
	})

	T.Run("disabled registration refuses and needs no registrar", func(t *testing.T) {
		t.Parallel()

		cfg := noSweepers()
		cfg.Registration.Disabled = true

		svc, err := NewService(t.Context(), cfg, testDBClient(t), &identitymock.StoreMock{},
			newArgon2(t), stubIssuer{})
		must.NoError(t, err)

		_, err = svc.Register(t.Context(), scope, &signin.Registration{User: &identity.User{}})
		test.ErrorIs(t, err, signin.ErrRegistrationNotConfigured)
	})

	T.Run("refuses open registration with no registrar", func(t *testing.T) {
		t.Parallel()

		svc, err := NewService(t.Context(), noSweepers(), testDBClient(t), &identitymock.StoreMock{},
			newArgon2(t), stubIssuer{})
		must.Error(t, err)
		test.Nil(t, svc)
		test.StrContains(t, err.Error(), "registrar")
	})

	T.Run("refuses a magic links block with no mailer", func(t *testing.T) {
		t.Parallel()

		svc, err := build(t, &Config{DefaultOwnerRoles: ownerRoles, MagicLinks: &MagicLinksConfig{TablePrefix: "app"}})
		must.Error(t, err)
		test.Nil(t, svc)
		test.StrContains(t, err.Error(), "mailer")
	})

	T.Run("refuses a nil config", func(t *testing.T) {
		t.Parallel()

		svc, err := build(t, nil)
		test.Error(t, err)
		test.Nil(t, svc)
	})

	T.Run("refuses an invalid config", func(t *testing.T) {
		t.Parallel()

		svc, err := build(t, &Config{DefaultOwnerRoles: ownerRoles, SecondFactor: "sometimes"})
		test.Error(t, err)
		test.Nil(t, svc)
	})

	T.Run("refuses a missing authenticator rather than defaulting one", func(t *testing.T) {
		t.Parallel()

		svc, err := NewService(t.Context(), noSweepers(), testDBClient(t), &identitymock.StoreMock{}, nil, stubIssuer{},
			WithRegistrar(stubRegistrar{}))
		test.ErrorIs(t, err, signin.ErrNilAuthenticator)
		test.Nil(t, svc)
	})

	T.Run("refuses a refresh lifetime shorter than the token it replaces", func(t *testing.T) {
		t.Parallel()

		cfg := &Config{
			DefaultOwnerRoles: ownerRoles,
			TokenTTL:          config.Duration(time.Hour),
			RefreshTokens:     RefreshTokensConfig{TablePrefix: "app", TTL: config.Duration(time.Minute), SweepInterval: pointer.To(config.Duration(0))},
		}

		svc, err := build(t, cfg)
		test.ErrorIs(t, err, signin.ErrRefreshTokenTTLTooShort)
		test.Nil(t, svc)
	})

	// Only a service that refuses superseded tokens compares one, so only it
	// refuses a check naming none before reading anything; the other goes on
	// to the table nobody migrated.
	T.Run("refuses superseded tokens only when the config says so", func(t *testing.T) {
		t.Parallel()

		refusing := noSweepers()
		refusing.RefreshTokens.RefuseSupersededTokens = true

		svc, err := build(t, refusing)
		must.NoError(t, err)
		test.ErrorIs(t, svc.CheckSignIn(t.Context(), scope, "family", ""), signin.ErrEmptyTokenID)

		svc, err = build(t, noSweepers())
		must.NoError(t, err)

		err = svc.CheckSignIn(t.Context(), scope, "family", "")
		must.Error(t, err)
		test.False(t, errors.Is(err, signin.ErrEmptyTokenID))
	})

	T.Run("applies explicit service options after the config's", func(t *testing.T) {
		t.Parallel()

		// The config names a refresh lifetime the service would refuse; an
		// explicit option after it replaces the token lifetime that made it too
		// short, which only works if the explicit one is applied last.
		cfg := &Config{
			DefaultOwnerRoles: ownerRoles,
			TokenTTL:          config.Duration(time.Hour),
			RefreshTokens:     RefreshTokensConfig{TablePrefix: "app", TTL: config.Duration(time.Minute), SweepInterval: pointer.To(config.Duration(0))},
		}

		svc, err := build(t, cfg, WithServiceOptions(signin.WithTokenTTL(time.Second)))
		must.NoError(t, err)
		test.NotNil(t, svc)
	})
}

// A build that fails after a sweeper has started stops it again. The sweepers
// run on the context NewService was handed, and neither store has a way to
// stop one, so a sweeper left behind by a failed build would run until the
// caller's context ended — for a caller that retries its boot, once per try.
func TestNewService_aFailedBuildLeavesNoSweeper(t *testing.T) {
	t.Parallel()

	client := testDBClient(t)

	synctest.Test(t, func(t *testing.T) {
		// A context nothing will cancel, so a sweeper left running is durably
		// blocked when this function returns, which synctest reports as a
		// deadlock rather than waiting on.
		ctx := context.Background()

		cfg := &Config{DefaultOwnerRoles: ownerRoles, MagicLinks: &MagicLinksConfig{TablePrefix: "app"}}

		// Both sweepers start, then the service itself refuses the nil
		// authenticator.
		svc, err := NewService(ctx, cfg, client, &identitymock.StoreMock{}, nil, stubIssuer{},
			WithRegistrar(stubRegistrar{}), WithMagicLinkMailer(discardingMailer{}))
		test.ErrorIs(t, err, signin.ErrNilAuthenticator)
		test.Nil(t, svc)
	})
}

// newArgon2 is a password hasher at its default cost.
func newArgon2(tb testing.TB) *argon2.Authenticator {
	tb.Helper()

	hasher, err := argon2.NewAuthenticator(&argon2.Config{})
	must.NoError(tb, err)

	return hasher
}
