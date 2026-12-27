-- Version 2: what primitives-go v3's oauth2server.Store has to remember. See
-- postgres_v2.sql for what each column and table is for, and why existing
-- registrations default to dynamically_registered.
--
-- The ALTERs have no IF NOT EXISTS because MySQL has none, so this version runs
-- once, which is what the consumer's migration tool records it for.
ALTER TABLE {{PREFIX}}oauth2_clients
    ADD COLUMN dynamically_registered BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE {{PREFIX}}oauth2_authorization_codes
    ADD KEY {{PREFIX}}oauth2_authorization_codes_client_id_idx (client_id);

ALTER TABLE {{PREFIX}}oauth2_access_tokens
    ADD KEY {{PREFIX}}oauth2_access_tokens_client_id_idx (client_id);

ALTER TABLE {{PREFIX}}oauth2_refresh_tokens
    ADD COLUMN family_issued_at DATETIME(6) NULL,
    ADD KEY {{PREFIX}}oauth2_refresh_tokens_client_id_idx (client_id);

CREATE TABLE IF NOT EXISTS {{PREFIX}}oauth2_revoked_families (
    family_id   VARCHAR(255) NOT NULL PRIMARY KEY,
    expires_at  DATETIME(6)  NOT NULL,

    KEY {{PREFIX}}oauth2_revoked_families_expires_at_idx (expires_at)
);
