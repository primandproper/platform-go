package oauth2serverstore

import (
	"context"
	"database/sql"
	stderrors "errors"
	"maps"
	"slices"
	"time"

	"github.com/primandproper/platform-go/v15/authentication/oauth2serverstore/internal/oauth2serverdb"

	"github.com/primandproper/primitives-go/v3/authentication/oauth2server"
	"github.com/primandproper/primitives-go/v3/database"
	platformerrors "github.com/primandproper/primitives-go/v3/errors"
)

// conflictAttempts is how many times a transaction the engine aborted with a
// deadlock or a serialization failure is run in total.
const conflictAttempts = 3

// errNothingWritten rolls an exchange back when the answer is a refusal rather
// than a fault. The refusal itself travels beside it, so the caller gets it as it
// was given instead of wrapped in whatever the transaction adds.
var errNothingWritten = platformerrors.New("the exchange was refused and nothing was written")

// credential is what exchange needs to know about the two things that can be
// exchanged for a token pair.
type credential[T any] struct {
	// consume is the guarded UPDATE, reporting how many rows it marked.
	consume func(ctx context.Context, q database.Tx, now time.Time) (int64, error)
	// read is the row behind the hash, or sql.ErrNoRows.
	read func(ctx context.Context, q database.Tx) (*T, error)
	// standing is the part of the record the outcome is decided from.
	standing func(record *T) standing
	// unredeemed copies a record as it was before consume marked it.
	unredeemed func(record *T) *T
}

// standing is what a stored credential says about whether it can be exchanged.
type standing struct {
	redeemedAt time.Time
	expiresAt  time.Time
	familyID   string
}

// exchange consumes a credential and stores the pair issued for it.
//
// One guarded UPDATE decides it, and everything after runs under the row lock it
// took: two requests carrying one credential cannot both be told they won, and
// there is no instant at which the credential is spent and its pair unwritten.
//
// It returns two errors. outcome is an answer, the package's sentinels or
// whatever issue returned, exactly as it was given; err is a store that could
// not say. The function may be run again after a conflict, so every captured
// result is assigned rather than accumulated.
//
// It is one function because the rule is the same for both credentials, and a
// difference between them is how a store ends up reporting a replay for
// something that merely expired.
func exchange[T any](
	ctx context.Context,
	s *Store,
	hash string,
	issue func(*T) (*oauth2server.AccessToken, *oauth2server.RefreshToken, error),
	c *credential[T],
) (result *T, outcome, err error) {
	if hash == "" {
		return nil, oauth2server.ErrEmptyIdentifier, nil
	}

	if issue == nil {
		return nil, oauth2server.ErrNilIssueFunc, nil
	}

	err = s.db.WithTransaction(ctx, func(q database.Tx) error {
		result, outcome = nil, nil

		now := s.now()

		consumed, txErr := c.consume(ctx, q, now)
		if txErr != nil {
			return platformerrors.Wrap(txErr, "consuming the credential")
		}

		// Re-read rather than reconstructed, so that what the caller acts on is
		// what is actually stored, redeemed_at included.
		record, txErr := c.read(ctx, q)
		if stderrors.Is(txErr, sql.ErrNoRows) {
			outcome = oauth2server.ErrNotFound

			return nil
		}

		if txErr != nil {
			return platformerrors.Wrap(txErr, "reading the credential")
		}

		at := c.standing(record)

		if consumed == 0 {
			result, outcome = redemptionOutcome(record, at.redeemedAt)

			return nil
		}

		if outcome, txErr = s.familyStanding(ctx, q, at.familyID, now); txErr != nil {
			return txErr
		}

		if outcome != nil {
			return errNothingWritten
		}

		access, refresh, issueErr := issue(c.unredeemed(record))
		if issueErr != nil {
			outcome = issueErr

			if stderrors.Is(issueErr, oauth2server.ErrCredentialForfeited) {
				return nil
			}

			return errNothingWritten
		}

		if outcome, txErr = s.storePair(ctx, q, access, refresh, now); txErr != nil {
			return txErr
		}

		if outcome != nil {
			return errNothingWritten
		}

		result = record

		return nil
	}, database.RetryOnConflict(conflictAttempts))

	if err != nil && !stderrors.Is(err, errNothingWritten) {
		return nil, nil, err
	}

	return result, outcome, nil
}

// redemptionOutcome explains a consume that the guarded UPDATE refused.
//
// A replayed credential comes back with its record, because the caller needs it
// to revoke what the credential issued. Anything else the predicate refused is
// expired or revoked, which is one answer, and the record would only invite the
// caller to act on it. Redeemed is asked first: a credential that was exchanged
// and then expired or revoked is still a replay.
func redemptionOutcome[T any](record *T, redeemedAt time.Time) (*T, error) {
	if !redeemedAt.IsZero() {
		return record, oauth2server.ErrAlreadyRedeemed
	}

	return nil, oauth2server.ErrExpired
}

// storePair writes the pair an issue function returned. The first result is a
// refusal, which the caller rolls back.
func (s *Store) storePair(
	ctx context.Context,
	q database.Tx,
	access *oauth2server.AccessToken,
	refresh *oauth2server.RefreshToken,
	now time.Time,
) (refusal, err error) {
	if access == nil || refresh == nil {
		return oauth2server.ErrNilRecord, nil
	}

	if access.Hash == "" || refresh.Hash == "" || access.FamilyID == "" || refresh.FamilyID == "" {
		return oauth2server.ErrEmptyIdentifier, nil
	}

	for _, familyID := range slices.Compact([]string{access.FamilyID, refresh.FamilyID}) {
		if refusal, err = s.familyStanding(ctx, q, familyID, now); refusal != nil || err != nil {
			return refusal, err
		}
	}

	// Each insert skips a row already there rather than raising, so zero rows is
	// how a taken hash is reported without parsing a dialect's SQLSTATE.
	stored, err := s.q.CreateAccessToken(ctx, q, createAccessTokenParams(access))
	if err != nil {
		return nil, platformerrors.Wrap(err, "storing access token")
	}

	if stored == 0 {
		return oauth2server.ErrRecordExists, nil
	}

	stored, err = s.q.CreateRefreshToken(ctx, q, createRefreshTokenParams(refresh))
	if err != nil {
		return nil, platformerrors.Wrap(err, "storing refresh token")
	}

	if stored == 0 {
		return oauth2server.ErrRecordExists, nil
	}

	return nil, nil
}

// familyStanding is familyRevoked as a refusal: ErrFamilyRevoked or nil.
func (s *Store) familyStanding(ctx context.Context, q database.Tx, familyID string, now time.Time) (refusal, err error) {
	revoked, err := s.familyRevoked(ctx, q, familyID, now)
	if err != nil {
		return nil, err
	}

	if revoked {
		return oauth2server.ErrFamilyRevoked, nil
	}

	return nil, nil
}

// familyRevoked reports whether a family is recorded as revoked at now.
func (s *Store) familyRevoked(
	ctx context.Context,
	q database.SQLQueryExecutor,
	familyID string,
	now time.Time,
) (bool, error) {
	if familyID == "" {
		return false, nil
	}

	row, err := s.q.GetRevokedFamily(ctx, q, oauth2serverdb.GetRevokedFamilyParams{FamilyID: familyID})
	if stderrors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, platformerrors.Wrap(err, "reading a token family's revocation")
	}

	return now.Before(row.ExpiresAt), nil
}

// recordRevoked records a family as revoked until the later of until and
// whatever was already recorded.
func (s *Store) recordRevoked(ctx context.Context, q database.Tx, familyID string, until time.Time) error {
	deadline := until.UTC().Truncate(time.Microsecond)

	if _, err := s.q.CreateRevokedFamily(ctx, q, oauth2serverdb.CreateRevokedFamilyParams{
		FamilyID:  familyID,
		ExpiresAt: deadline,
	}); err != nil {
		return platformerrors.Wrap(err, "recording a token family's revocation")
	}

	if _, err := s.q.ExtendRevokedFamily(ctx, q, oauth2serverdb.ExtendRevokedFamilyParams{
		ExpiresAt:  deadline,
		FamilyID:   familyID,
		ExtendedTo: deadline,
	}); err != nil {
		return platformerrors.Wrap(err, "extending a token family's revocation")
	}

	return nil
}

// endClient removes a registration and revokes every family it issued, reporting
// how many registrations it removed.
//
// Each family is recorded as revoked until the last expiry among the records held
// for it, which is the last instant anything it holds could be presented: the
// client is gone, so nothing new can be minted into it.
func (s *Store) endClient(ctx context.Context, q database.Tx, clientID string, now time.Time) (int64, error) {
	// First, so that the row lock is held while the families are read.
	removed, err := s.q.DeleteClient(ctx, q, oauth2serverdb.DeleteClientParams{ID: clientID})
	if err != nil {
		return 0, platformerrors.Wrap(err, "removing client registration")
	}

	deadlines, err := s.clientFamilies(ctx, q, clientID)
	if err != nil {
		return 0, err
	}

	// In a fixed order, so that two of these running at once take their locks the
	// same way round.
	for _, familyID := range slices.Sorted(maps.Keys(deadlines)) {
		if familyID == "" || !now.Before(deadlines[familyID]) {
			continue
		}

		if err = s.recordRevoked(ctx, q, familyID, deadlines[familyID]); err != nil {
			return 0, err
		}
	}

	if _, err = s.q.RevokeClientAccessTokens(ctx, q, oauth2serverdb.RevokeClientAccessTokensParams{
		RevokedAt: stamp(now),
		ClientID:  clientID,
	}); err != nil {
		return 0, platformerrors.Wrap(err, "revoking a client's access tokens")
	}

	if _, err = s.q.RevokeClientRefreshTokens(ctx, q, oauth2serverdb.RevokeClientRefreshTokensParams{
		RevokedAt: stamp(now),
		ClientID:  clientID,
	}); err != nil {
		return 0, platformerrors.Wrap(err, "revoking a client's refresh tokens")
	}

	return removed, nil
}

// clientFamilies reads every family a registration has issued, each with the last
// expiry among the records held for it.
func (s *Store) clientFamilies(ctx context.Context, q database.Tx, clientID string) (map[string]time.Time, error) {
	deadlines := map[string]time.Time{}

	extend := func(familyID string, expiresAt time.Time) {
		if held, ok := deadlines[familyID]; !ok || expiresAt.After(held) {
			deadlines[familyID] = expiresAt
		}
	}

	codes, err := s.q.ListClientCodeFamilies(ctx, q, oauth2serverdb.ListClientCodeFamiliesParams{ClientID: clientID})
	if err != nil {
		return nil, platformerrors.Wrap(err, "listing a client's authorization code families")
	}

	for i := range codes {
		extend(codes[i].FamilyID, codes[i].ExpiresAt)
	}

	access, err := s.q.ListClientAccessFamilies(ctx, q, oauth2serverdb.ListClientAccessFamiliesParams{ClientID: clientID})
	if err != nil {
		return nil, platformerrors.Wrap(err, "listing a client's access token families")
	}

	for i := range access {
		extend(access[i].FamilyID, access[i].ExpiresAt)
	}

	refresh, err := s.q.ListClientRefreshFamilies(ctx, q, oauth2serverdb.ListClientRefreshFamiliesParams{ClientID: clientID})
	if err != nil {
		return nil, platformerrors.Wrap(err, "listing a client's refresh token families")
	}

	for i := range refresh {
		extend(refresh[i].FamilyID, refresh[i].ExpiresAt)
	}

	return deadlines, nil
}
