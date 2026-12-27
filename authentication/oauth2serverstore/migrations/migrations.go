/*
Package migrations supplies the authorization server's DDL, rendered for a
dialect and table prefix.

Five tables: registered clients, authorization codes, access tokens, refresh
tokens, and the token families that have been revoked. They are created together
because the store that reads them is one interface, and a deployment missing one
has an authorization server that fails at whichever step that one serves.

# Upgrading a database that already has them

The schema is a run of versions, and one that has shipped is never edited. A
database created before version 2 hands SQLSince(dialect, prefix, 1) to its own
next migration. Version 2 marks every registration already there as having come
through /register, since nothing in a version 1 row says otherwise; a deployment
that seeded clients of its own clears dynamically_registered on those.

# A fresh install

The platform deliberately does not ship a numbered migration file. Migration
files are numbered globally per consumer, so a platform-owned number would
collide with the consumer's own the moment either side added one. The version is
therefore always the consumer's to choose.

If you already run database/migrate, hand SQL to WithGeneratedMigration and the
tables are created by your normal migration run — no DDL copied into your
repository, nothing to keep in sync as this package evolves:

	ddl, err := migrations.SQL(dialect.Postgres, oauth2serverstore.DefaultTablePrefix)
	// ...
	m, err := migrate.New(dialect.Postgres, myMigrations,
		migrate.WithGeneratedMigration(42, "create_oauth2_tables", ddl),
	)

Statements is the same DDL split into individually executable statements, for
callers running it some other way — a different migration tool, or a test that
just wants the tables.

The rendering and prefix vetting live in database/ddl, shared with every other
schema-shipping package in this module.
*/
package migrations

import (
	_ "embed"

	"github.com/primandproper/primitives-go/v3/database/ddl"
	"github.com/primandproper/primitives-go/v3/database/dialect"
	platformerrors "github.com/primandproper/primitives-go/v3/errors"
)

// component names this package in the errors its schemas raise.
const component = "oauth2server"

//go:embed postgres.sql
var postgresV1 string

//go:embed mysql.sql
var mysqlV1 string

//go:embed sqlite.sql
var sqliteV1 string

//go:embed postgres_v2.sql
var postgresV2 string

//go:embed mysql_v2.sql
var mysqlV2 string

//go:embed sqlite_v2.sql
var sqliteV2 string

// sequence is this package's schema over time, in the order it runs. It is
// unexported so that nothing outside this file can append to it or overwrite a
// version that has shipped.
var sequence = ddl.Migrations{
	{Version: 1, Schema: ddl.Schema{Component: component, Postgres: postgresV1, MySQL: mysqlV1, SQLite: sqliteV1}},
	{Version: 2, Schema: ddl.Schema{Component: component, Postgres: postgresV2, MySQL: mysqlV2, SQLite: sqliteV2}},
}

// Latest is the version a database is at once it has run everything this
// package ships — what a consumer records beside the migration that ran it, and
// passes to StatementsSince or SQLSince the next time this package adds one.
func Latest() uint64 {
	return sequence.Latest()
}

// Statements renders every version's DDL for the dialect against the given
// table prefix, in version order, split into individually executable
// statements, each table before its indexes. It is a fresh install:
// StatementsSince from version 0.
func Statements(d dialect.Dialect, prefix string) ([]string, error) {
	return StatementsSince(d, prefix, 0)
}

// StatementsSince renders what a database at version still owes, in version
// order, as individually executable statements. A database already at Latest
// owes nothing and gets no statements.
//
// The dialect and the prefix are checked even when nothing is owed, so a caller
// learns about a misconfiguration the first time it renders rather than the
// first time this package ships a version.
func StatementsSince(d dialect.Dialect, prefix string, version uint64) ([]string, error) {
	owed, err := since(d, prefix, version)
	if err != nil {
		return nil, err
	}

	return owed.Statements(d, prefix)
}

// SQL renders the same DDL as Statements, joined back into one migration body.
// It is what you hand to database/migrate's WithGeneratedMigration, so the
// tables are created by the consumer's own migration run instead of being
// copied into their repository.
func SQL(d dialect.Dialect, prefix string) (string, error) {
	return SQLSince(d, prefix, 0)
}

// SQLSince renders the same DDL as StatementsSince, joined back into one
// migration body — what a consumer whose database already has the tables hands
// to WithGeneratedMigration as a migration of their own. A database already at
// Latest gets the empty body.
func SQLSince(d dialect.Dialect, prefix string, version uint64) (string, error) {
	owed, err := since(d, prefix, version)
	if err != nil {
		return "", err
	}

	return owed.SQL(d, prefix)
}

// since is the part of a splice that can be refused before anything renders:
// the dialect, the prefix, and a version this package has never shipped.
//
// The last is an error rather than an empty result. A database claiming a
// version past Latest was migrated by a newer release than the one running now,
// and "nothing to do" would be the answer that lets an older binary go on
// writing tables whose shape it does not know.
func since(d dialect.Dialect, prefix string, version uint64) (ddl.Migrations, error) {
	if !d.Valid() {
		return nil, platformerrors.Wrapf(dialect.ErrUnsupported, "%s migration dialect %q", component, d)
	}

	if err := sequence.ValidatePrefix(prefix); err != nil {
		return nil, err
	}

	if latest := sequence.Latest(); version > latest {
		return nil, platformerrors.Wrapf(platformerrors.ErrUnrecognizedInputValue,
			"%s migration version %d is past the latest this package ships, %d", component, version, latest)
	}

	return sequence.Since(version)
}

// ValidatePrefix reports whether prefix yields legal SQL identifiers for every
// table and index any version of this package creates.
//
// The longest identifier here is the authorization code table's expiry index,
// which is 49 bytes before a prefix is applied — so the room a prefix has is
// noticeably smaller than it is for a schema with shorter names, and a prefix
// that works elsewhere in this module can fail here. That is exactly the case
// this check exists to catch before a migration half runs.
func ValidatePrefix(prefix string) error {
	return sequence.ValidatePrefix(prefix)
}
