CREATE INDEX IF NOT EXISTS idx_journal_entries_pagination ON journal_entries(org_id, created_at, id);
