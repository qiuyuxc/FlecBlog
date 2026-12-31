INSERT INTO settings (key, value, "group", is_public)
VALUES ('oidc_provider.enabled', 'false', 'oauth', FALSE)
ON CONFLICT ("group", key) DO NOTHING;

CREATE TABLE IF NOT EXISTS oidc_clients (
    client_id TEXT PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    redirect_uri TEXT NOT NULL,
    secret_hash BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS oidc_signing_keys (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    private_key BYTEA NOT NULL
);

CREATE TABLE IF NOT EXISTS oidc_grants (
    id BIGSERIAL PRIMARY KEY,
    client_id TEXT NOT NULL REFERENCES oidc_clients(client_id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_version BIGINT NOT NULL,
    issuer TEXT NOT NULL,
    scope TEXT NOT NULL,
    nonce TEXT NOT NULL,
    challenge TEXT NOT NULL,
    code_hash BYTEA UNIQUE,
    access_hash BYTEA UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    CHECK ((code_hash IS NULL) <> (access_hash IS NULL))
);
CREATE INDEX IF NOT EXISTS idx_oidc_grants_expiry ON oidc_grants (expires_at);
