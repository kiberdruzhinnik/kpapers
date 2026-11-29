CREATE TABLE feed_searches (
    id TEXT PRIMARY KEY NOT NULL,
    feed_id TEXT NOT NULL UNIQUE,
    term TEXT NOT NULL CHECK (length(trim(term)) > 0),
    year INTEGER NOT NULL CHECK (year BETWEEN 1 AND 9999),
    last_attempt_at TEXT,
    last_result TEXT CHECK (last_result IS NULL OR last_result IN ('success', 'failure')),
    last_error TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (feed_id) REFERENCES feeds(id) ON DELETE CASCADE
);

CREATE TABLE discovered_threads (
    id TEXT PRIMARY KEY NOT NULL,
    search_id TEXT NOT NULL,
    title TEXT NOT NULL,
    canonical_url TEXT NOT NULL,
    month INTEGER NOT NULL CHECK (month BETWEEN 1 AND 12),
    first_seen_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (search_id, canonical_url),
    FOREIGN KEY (search_id) REFERENCES feed_searches(id) ON DELETE CASCADE
);

CREATE INDEX idx_discovered_threads_search_month
    ON discovered_threads(search_id, month);

INSERT INTO application_settings (key, value)
VALUES ('forum_discovery_interval_seconds', '3600')
ON CONFLICT(key) DO NOTHING;
