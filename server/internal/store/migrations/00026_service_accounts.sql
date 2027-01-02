-- Service accounts (docs/docs/security/service-accounts.md): non-human principals that read the vaults their creator gave them, signing in with a
-- token. The server keeps only the verifier of the token's auth key, the keyset sealed with a key it never sees, the
-- public keys and the creator's signature over them. Deleting the creator deletes its service accounts.

-- +goose Up
CREATE TABLE service_accounts (
    id              uuid PRIMARY KEY,
    created_by      text NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    enc_name        bytea NOT NULL CHECK (octet_length(enc_name) BETWEEN 1 AND 1024),
    verifier        bytea NOT NULL CHECK (octet_length(verifier) = 32),
    enc_keyset      bytea NOT NULL CHECK (octet_length(enc_keyset) BETWEEN 1 AND 1024),
    kem_pub         bytea NOT NULL CHECK (octet_length(kem_pub) BETWEEN 1 AND 4096),
    sign_pub        bytea NOT NULL CHECK (octet_length(sign_pub) = 32),
    kem_sig         bytea NOT NULL CHECK (octet_length(kem_sig) = 64),
    creator_sig     bytea NOT NULL CHECK (octet_length(creator_sig) = 64),
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    last_used_at    timestamptz,
    -- Every sign-in waits for the creator's approval; it can be turned on, never off.
    require_approval boolean NOT NULL DEFAULT false
);

CREATE INDEX service_accounts_created_by_idx ON service_accounts (created_by);

CREATE TABLE service_account_vaults (
    service_account_id uuid NOT NULL REFERENCES service_accounts (id) ON DELETE CASCADE,
    vault_id        uuid NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    wrapped_key     bytea NOT NULL CHECK (octet_length(wrapped_key) BETWEEN 1 AND 4096),
    key_generation  bigint NOT NULL CHECK (key_generation >= 1),
    granted_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (service_account_id, vault_id)
);

CREATE INDEX service_account_vaults_vault_idx ON service_account_vaults (vault_id);

CREATE TABLE service_account_sessions (
    token_hash      bytea PRIMARY KEY,
    service_account_id uuid NOT NULL REFERENCES service_accounts (id) ON DELETE CASCADE,
    expires_at      timestamptz NOT NULL
);

CREATE INDEX service_account_sessions_account_idx ON service_account_sessions (service_account_id);

-- +goose Down
DROP TABLE service_account_sessions;
DROP TABLE service_account_vaults;
DROP TABLE service_accounts;
