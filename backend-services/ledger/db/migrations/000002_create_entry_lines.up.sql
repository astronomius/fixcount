CREATE TABLE IF NOT EXISTS entry_lines (
    id UUID PRIMARY KEY,
    org_id VARCHAR(64) NOT NULL,
    journal_entry_id VARCHAR(64) NOT NULL,
    account_id VARCHAR(64) NOT NULL,
    debit_amount BIGINT NOT NULL DEFAULT 0,
    credit_amount BIGINT NOT NULL DEFAULT 0,
    currency VARCHAR(3) NOT NULL,
    scale INTEGER NOT NULL,
    
    -- Enforces that a line cannot represent both debit and credit, nor neither
    CONSTRAINT chk_single_leg CHECK (
        (debit_amount > 0 AND credit_amount = 0) OR
        (credit_amount > 0 AND debit_amount = 0)
    ),
    
    CONSTRAINT fk_entry_lines_journal FOREIGN KEY (org_id, journal_entry_id) REFERENCES journal_entries(org_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_entry_lines_journal_entry_id ON entry_lines(journal_entry_id);
CREATE INDEX IF NOT EXISTS idx_entry_lines_account_id ON entry_lines(account_id);
CREATE INDEX IF NOT EXISTS idx_entry_lines_org_id ON entry_lines(org_id);
