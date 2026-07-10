CREATE TABLE IF NOT EXISTS journal_entries (
    id VARCHAR(64) PRIMARY KEY,
    org_id VARCHAR(64) NOT NULL,
    date TIMESTAMPTZ NOT NULL,
    memo TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_journal_entries_org_id UNIQUE (org_id, id)
);

CREATE INDEX IF NOT EXISTS idx_journal_entries_org_id ON journal_entries(org_id);
CREATE INDEX IF NOT EXISTS idx_journal_entries_date ON journal_entries(date);
