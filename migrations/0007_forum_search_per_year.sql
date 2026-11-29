ALTER TABLE discovered_threads RENAME TO discovered_threads_old;
ALTER TABLE feed_searches RENAME TO feed_searches_old;

CREATE TABLE feed_searches (
    id TEXT PRIMARY KEY NOT NULL,
    feed_id TEXT NOT NULL,
    term TEXT NOT NULL CHECK (length(trim(term)) > 0),
    year INTEGER NOT NULL CHECK (year BETWEEN 1 AND 9999),
    last_attempt_at TEXT,
    last_result TEXT CHECK (last_result IS NULL OR last_result IN ('success', 'failure')),
    last_error TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (feed_id, year),
    FOREIGN KEY (feed_id) REFERENCES feeds(id) ON DELETE CASCADE
);

INSERT INTO feed_searches
    (id, feed_id, term, year, last_attempt_at, last_result, last_error, created_at, updated_at)
SELECT id, feed_id, term, year, last_attempt_at, last_result, last_error, created_at, updated_at
FROM feed_searches_old;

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

INSERT INTO discovered_threads
    (id, search_id, title, canonical_url, month, first_seen_at, last_seen_at)
SELECT id, search_id, title, canonical_url, month, first_seen_at, last_seen_at
FROM discovered_threads_old;

DROP TABLE discovered_threads_old;
DROP TABLE feed_searches_old;

CREATE INDEX idx_discovered_threads_search_month
    ON discovered_threads(search_id, month);
