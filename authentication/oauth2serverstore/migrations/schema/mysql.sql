CREATE TABLE IF NOT EXISTS oauth2_clients (
    id                          VARCHAR(255) NOT NULL PRIMARY KEY,
    secret_hash                 VARCHAR(255) NOT NULL,
    name                        TEXT         NOT NULL,
    redirect_uris               TEXT         NOT NULL,
    grant_types                 TEXT         NOT NULL,
    response_types              TEXT         NOT NULL,
    scopes                      TEXT         NOT NULL,
    token_endpoint_auth_method  VARCHAR(64)  NOT NULL,
    created_at                  DATETIME(6)  NOT NULL,
    expires_at                  DATETIME(6)  NULL,
    KEY oauth2_clients_expires_at_idx (expires_at)
);

CREATE TABLE IF NOT EXISTS oauth2_authorization_codes (
    hash            VARCHAR(255) NOT NULL PRIMARY KEY,
    client_id       VARCHAR(255) NOT NULL,
    family_id       VARCHAR(255) NOT NULL,
    redirect_uri    TEXT         NOT NULL,
    code_challenge  VARCHAR(255) NOT NULL,
    nonce           TEXT         NOT NULL,
    subject_id      VARCHAR(255) NOT NULL,
    subject_claims  TEXT         NOT NULL,
    scopes          TEXT         NOT NULL,
    resources       TEXT         NOT NULL,
    issued_at       DATETIME(6)  NOT NULL,
    expires_at      DATETIME(6)  NOT NULL,
    redeemed_at     DATETIME(6)  NULL,
    KEY oauth2_authorization_codes_expires_at_idx (expires_at)
);

CREATE TABLE IF NOT EXISTS oauth2_access_tokens (
    hash            VARCHAR(255) NOT NULL PRIMARY KEY,
    client_id       VARCHAR(255) NOT NULL,
    family_id       VARCHAR(255) NOT NULL,
    subject_id      VARCHAR(255) NOT NULL,
    subject_claims  TEXT         NOT NULL,
    scopes          TEXT         NOT NULL,
    audience        TEXT         NOT NULL,
    issued_at       DATETIME(6)  NOT NULL,
    expires_at      DATETIME(6)  NOT NULL,
    revoked_at      DATETIME(6)  NULL,
    KEY oauth2_access_tokens_expires_at_idx (expires_at),
    KEY oauth2_access_tokens_family_id_idx (family_id),
    KEY oauth2_access_tokens_subject_id_idx (subject_id)
);

CREATE TABLE IF NOT EXISTS oauth2_refresh_tokens (
    hash            VARCHAR(255) NOT NULL PRIMARY KEY,
    client_id       VARCHAR(255) NOT NULL,
    family_id       VARCHAR(255) NOT NULL,
    subject_id      VARCHAR(255) NOT NULL,
    subject_claims  TEXT         NOT NULL,
    scopes          TEXT         NOT NULL,
    audience        TEXT         NOT NULL,
    resources       TEXT         NOT NULL,
    issued_at       DATETIME(6)  NOT NULL,
    expires_at      DATETIME(6)  NOT NULL,
    redeemed_at     DATETIME(6)  NULL,
    revoked_at      DATETIME(6)  NULL,
    KEY oauth2_refresh_tokens_expires_at_idx (expires_at),
    KEY oauth2_refresh_tokens_family_id_idx (family_id),
    KEY oauth2_refresh_tokens_subject_id_idx (subject_id)
);

ALTER TABLE oauth2_clients
    ADD COLUMN dynamically_registered BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE oauth2_authorization_codes
    ADD KEY oauth2_authorization_codes_client_id_idx (client_id);

ALTER TABLE oauth2_access_tokens
    ADD KEY oauth2_access_tokens_client_id_idx (client_id);

ALTER TABLE oauth2_refresh_tokens
    ADD COLUMN family_issued_at DATETIME(6) NULL,
    ADD KEY oauth2_refresh_tokens_client_id_idx (client_id);

CREATE TABLE IF NOT EXISTS oauth2_revoked_families (
    family_id   VARCHAR(255) NOT NULL PRIMARY KEY,
    expires_at  DATETIME(6)  NOT NULL,
    KEY oauth2_revoked_families_expires_at_idx (expires_at)
);

