CREATE TABLE manual_search_month_urls (
    search_id TEXT NOT NULL,
    month INTEGER NOT NULL CHECK (month BETWEEN 1 AND 12),
    url TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (search_id, month),
    FOREIGN KEY (search_id) REFERENCES feed_searches(id) ON DELETE CASCADE
);
