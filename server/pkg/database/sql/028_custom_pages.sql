CREATE TABLE IF NOT EXISTS custom_pages (
    id BIGSERIAL PRIMARY KEY,
    title VARCHAR(120) NOT NULL,
    path VARCHAR(240) NOT NULL UNIQUE,
    html TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS custom_page_visitors (
    page_id BIGINT NOT NULL REFERENCES custom_pages(id) ON DELETE CASCADE,
    visitor_id VARCHAR(64) NOT NULL,
    PRIMARY KEY (page_id, visitor_id)
);
