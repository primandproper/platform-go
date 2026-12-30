-- Version 2: what primitives-go v3's oauth2server.Store has to remember that
-- version 1 had nowhere to put.
--
-- dynamically_registered decides whether a signed-in user is asked before this
-- client gets a code, and false is the trusting answer. The default is TRUE
-- because a row that predates the column could have come through /register and
-- nothing in it says whether it did. The cost of guessing wrong that way is a
-- consent page; the other way it is a code handed to a stranger's client. A
-- deployment that seeded clients of its own sets theirs to FALSE.
ALTER TABLE {{PREFIX}}oauth2_clients
    ADD COLUMN IF NOT EXISTS dynamically_registered BOOLEAN NOT NULL DEFAULT TRUE;

-- NULL on a token minted before the column existed, which the server reads as a
-- family that began when that token was issued.
ALTER TABLE {{PREFIX}}oauth2_refresh_tokens
    ADD COLUMN IF NOT EXISTS family_issued_at TIMESTAMPTZ;

-- The families that are over, each kept until expires_at: the last instant
-- anything the family could hold is still live. Marking the tokens a revocation
-- finds is not enough on its own, because a rotation that consumed its token
-- just before can write its successors just after. Every insert checks here.
CREATE TABLE IF NOT EXISTS {{PREFIX}}oauth2_revoked_families (
    family_id   TEXT PRIMARY KEY,
    expires_at  TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS {{PREFIX}}oauth2_revoked_families_expires_at_idx
    ON {{PREFIX}}oauth2_revoked_families (expires_at);

-- Ending a registration ends what it issued, which is a read and a write per
-- table keyed on the client.
CREATE INDEX IF NOT EXISTS {{PREFIX}}oauth2_authorization_codes_client_id_idx
    ON {{PREFIX}}oauth2_authorization_codes (client_id);

CREATE INDEX IF NOT EXISTS {{PREFIX}}oauth2_access_tokens_client_id_idx
    ON {{PREFIX}}oauth2_access_tokens (client_id);

CREATE INDEX IF NOT EXISTS {{PREFIX}}oauth2_refresh_tokens_client_id_idx
    ON {{PREFIX}}oauth2_refresh_tokens (client_id);
