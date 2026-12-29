-- Version 2: what primitives-go v3's oauth2server.Store has to remember. See
-- postgres_v2.sql for what each column and table is for, and why existing
-- registrations default to dynamically_registered.
--
-- SQLite has no ADD COLUMN IF NOT EXISTS, so this version runs once, which is
-- what the consumer's migration tool records it for.
ALTER TABLE {{PREFIX}}oauth2_clients
    ADD COLUMN dynamically_registered BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE {{PREFIX}}oauth2_refresh_tokens
    ADD COLUMN family_issued_at DATETIME;

CREATE TABLE IF NOT EXISTS {{PREFIX}}oauth2_revoked_families (
    family_id   TEXT PRIMARY KEY,
    expires_at  DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS {{PREFIX}}oauth2_revoked_families_expires_at_idx
    ON {{PREFIX}}oauth2_revoked_families (expires_at);

CREATE INDEX IF NOT EXISTS {{PREFIX}}oauth2_authorization_codes_client_id_idx
    ON {{PREFIX}}oauth2_authorization_codes (client_id);

CREATE INDEX IF NOT EXISTS {{PREFIX}}oauth2_access_tokens_client_id_idx
    ON {{PREFIX}}oauth2_access_tokens (client_id);

CREATE INDEX IF NOT EXISTS {{PREFIX}}oauth2_refresh_tokens_client_id_idx
    ON {{PREFIX}}oauth2_refresh_tokens (client_id);
