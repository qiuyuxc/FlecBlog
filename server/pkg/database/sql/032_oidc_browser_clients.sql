-- 已注册的应用继续使用原有密钥。浏览器应用只允许通过 S256 PKCE 兑换授权码。
ALTER TABLE oidc_clients
    ADD COLUMN IF NOT EXISTS is_public BOOLEAN NOT NULL DEFAULT FALSE
    CHECK (NOT is_public OR octet_length(secret_hash) = 0);
