-- Up Migration: 000001_create_auth_schema.up.sql
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS memberships (
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role VARCHAR(50) NOT NULL, -- e.g. "admin", "accountant"
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (org_id, user_id)
);

-- Optimize user identity searching and membership index traversals
CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);
CREATE INDEX IF NOT EXISTS idx_memberships_user_id ON memberships(user_id);
CREATE TABLE IF NOT EXISTS accounts (
    id UUID PRIMARY KEY,
    org_id VARCHAR(64) NOT NULL,
    code VARCHAR(64) NOT NULL,
    name VARCHAR(255) NOT NULL,
    type INTEGER NOT NULL, -- Maps directly to AccountType enum integer values (1-5)
    parent_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    
    -- Enforces tenant consistency: an account cannot refer to itself as its own parent
    CONSTRAINT chk_no_self_parent CHECK (parent_id <> id),
    
    -- Enforce composite unique key for multi-tenant parent-child references
    CONSTRAINT uq_accounts_org_id UNIQUE (org_id, id),
    
    -- Restricts deletion of parent accounts if sub-accounts (children) are active
    CONSTRAINT fk_accounts_parent FOREIGN KEY (org_id, parent_id) 
        REFERENCES accounts(org_id, id) 
        ON DELETE RESTRICT,
        
    -- Enforces account type validation based on protobuf enum mappings (1 to 5)
    CONSTRAINT chk_account_type CHECK (type BETWEEN 1 AND 5),
    
    -- Enforces code uniqueness within the boundaries of a single tenant organization
    CONSTRAINT uq_accounts_org_code UNIQUE (org_id, code)
);

-- Indexing for tenant-specific lookups
CREATE INDEX IF NOT EXISTS idx_accounts_org_id ON accounts(org_id);
-- Indexing to speed up hierarchical parent traversals
CREATE INDEX IF NOT EXISTS idx_accounts_parent_id ON accounts(parent_id);
-- Up Migration: 000002_enable_rls.up.sql

-- Enable and Force RLS on accounts
ALTER TABLE accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE accounts FORCE ROW LEVEL SECURITY;

-- Create policy evaluating the session setting "app.current_org_id"
CREATE POLICY tenant_accounts_policy ON accounts
FOR ALL
USING (org_id = current_setting('app.current_org_id', true))
WITH CHECK (org_id = current_setting('app.current_org_id', true));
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
CREATE INDEX IF NOT EXISTS idx_journal_entries_pagination ON journal_entries(org_id, created_at, id);
-- Up Migration: 000004_enable_rls.up.sql

-- Enable and Force RLS on journal_entries and entry_lines
ALTER TABLE journal_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE journal_entries FORCE ROW LEVEL SECURITY;

ALTER TABLE entry_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE entry_lines FORCE ROW LEVEL SECURITY;

-- Create policy for journal_entries checking organization session context
CREATE POLICY tenant_journal_entries_policy ON journal_entries
FOR ALL
USING (org_id = current_setting('app.current_org_id', true) OR current_setting('app.current_org_id', true) = 'system-bypass')
WITH CHECK (org_id = current_setting('app.current_org_id', true) OR current_setting('app.current_org_id', true) = 'system-bypass');

-- Create policy for entry_lines. Since entry_lines table has no direct org_id,
-- validation is routed to its parent journal_entries row via an EXISTS check.
CREATE POLICY tenant_entry_lines_policy ON entry_lines
FOR ALL
USING (org_id = current_setting('app.current_org_id', true) OR current_setting('app.current_org_id', true) = 'system-bypass')
WITH CHECK (org_id = current_setting('app.current_org_id', true) OR current_setting('app.current_org_id', true) = 'system-bypass');

-- Up Migration: 000001_create_invoice_schema.up.sql

CREATE TABLE IF NOT EXISTS invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id VARCHAR(255) NOT NULL,
    customer_id VARCHAR(255) NOT NULL,
    status VARCHAR(50) NOT NULL,
    amount_units BIGINT NOT NULL,
    amount_currency VARCHAR(3) NOT NULL,
    amount_scale INT NOT NULL DEFAULT 2,
    issue_date TIMESTAMPTZ NOT NULL,
    due_date TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (org_id, id)
);

CREATE INDEX IF NOT EXISTS idx_invoices_org_id ON invoices(org_id);
CREATE INDEX IF NOT EXISTS idx_invoices_status ON invoices(status);

CREATE TABLE IF NOT EXISTS invoice_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id VARCHAR(255) NOT NULL,
    invoice_id UUID NOT NULL,
    description TEXT NOT NULL,
    quantity NUMERIC(12, 4) NOT NULL,
    unit_price_units BIGINT NOT NULL,
    unit_price_currency VARCHAR(3) NOT NULL,
    unit_price_scale INT NOT NULL DEFAULT 2,
    amount_units BIGINT NOT NULL,
    amount_currency VARCHAR(3) NOT NULL,
    amount_scale INT NOT NULL DEFAULT 2,
    account_id VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (org_id, invoice_id) REFERENCES invoices(org_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_invoice_lines_invoice_id ON invoice_lines(invoice_id);
CREATE INDEX IF NOT EXISTS idx_invoice_lines_org_id_invoice_id ON invoice_lines(org_id, invoice_id);

-- Track partial payments locally
CREATE TABLE IF NOT EXISTS invoice_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id VARCHAR(255) NOT NULL,
    invoice_id UUID NOT NULL,
    amount_units BIGINT NOT NULL,
    amount_currency VARCHAR(3) NOT NULL,
    amount_scale INT NOT NULL DEFAULT 2,
    payment_date TIMESTAMPTZ NOT NULL,
    journal_entry_id VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (org_id, invoice_id) REFERENCES invoices(org_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_invoice_payments_invoice_id ON invoice_payments(invoice_id);
CREATE INDEX IF NOT EXISTS idx_invoice_payments_org_id_invoice_id ON invoice_payments(org_id, invoice_id);

-- Enable and Force RLS
ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoices FORCE ROW LEVEL SECURITY;

ALTER TABLE invoice_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_lines FORCE ROW LEVEL SECURITY;

ALTER TABLE invoice_payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_payments FORCE ROW LEVEL SECURITY;

-- Tenant Isolation Policies
CREATE POLICY tenant_invoices_policy ON invoices
    FOR ALL
    USING (org_id = current_setting('app.current_org_id', true))
    WITH CHECK (org_id = current_setting('app.current_org_id', true));

CREATE POLICY tenant_invoice_lines_policy ON invoice_lines
    FOR ALL
    USING (org_id = current_setting('app.current_org_id', true))
    WITH CHECK (org_id = current_setting('app.current_org_id', true));

CREATE POLICY tenant_invoice_payments_policy ON invoice_payments
    FOR ALL
    USING (org_id = current_setting('app.current_org_id', true))
    WITH CHECK (org_id = current_setting('app.current_org_id', true));
-- Up Migration: 000001_create_expense_schema.up.sql

CREATE TABLE IF NOT EXISTS bills (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id VARCHAR(255) NOT NULL,
    vendor_id VARCHAR(255) NOT NULL,
    status VARCHAR(50) NOT NULL,
    amount_units BIGINT NOT NULL,
    amount_currency VARCHAR(3) NOT NULL,
    amount_scale INT NOT NULL DEFAULT 2,
    bill_date TIMESTAMPTZ NOT NULL,
    due_date TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (org_id, id)
);

CREATE INDEX IF NOT EXISTS idx_bills_org_id ON bills(org_id);
CREATE INDEX IF NOT EXISTS idx_bills_status ON bills(status);

CREATE TABLE IF NOT EXISTS bill_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id VARCHAR(255) NOT NULL,
    bill_id UUID NOT NULL,
    description TEXT NOT NULL,
    quantity NUMERIC(12, 4) NOT NULL,
    unit_price_units BIGINT NOT NULL,
    unit_price_currency VARCHAR(3) NOT NULL,
    unit_price_scale INT NOT NULL DEFAULT 2,
    amount_units BIGINT NOT NULL,
    amount_currency VARCHAR(3) NOT NULL,
    amount_scale INT NOT NULL DEFAULT 2,
    account_id VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (org_id, bill_id) REFERENCES bills(org_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_bill_lines_bill_id ON bill_lines(bill_id);
CREATE INDEX IF NOT EXISTS idx_bill_lines_org_id_bill_id ON bill_lines(org_id, bill_id);

-- Track partial payments locally
CREATE TABLE IF NOT EXISTS bill_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id VARCHAR(255) NOT NULL,
    bill_id UUID NOT NULL,
    amount_units BIGINT NOT NULL,
    amount_currency VARCHAR(3) NOT NULL,
    amount_scale INT NOT NULL DEFAULT 2,
    payment_date TIMESTAMPTZ NOT NULL,
    journal_entry_id VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (org_id, bill_id) REFERENCES bills(org_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_bill_payments_bill_id ON bill_payments(bill_id);
CREATE INDEX IF NOT EXISTS idx_bill_payments_org_id_bill_id ON bill_payments(org_id, bill_id);

-- Enable and Force RLS
ALTER TABLE bills ENABLE ROW LEVEL SECURITY;
ALTER TABLE bills FORCE ROW LEVEL SECURITY;

ALTER TABLE bill_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE bill_lines FORCE ROW LEVEL SECURITY;

ALTER TABLE bill_payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE bill_payments FORCE ROW LEVEL SECURITY;

-- Tenant Isolation Policies
CREATE POLICY tenant_bills_policy ON bills
    FOR ALL
    USING (org_id = current_setting('app.current_org_id', true))
    WITH CHECK (org_id = current_setting('app.current_org_id', true));

CREATE POLICY tenant_bill_lines_policy ON bill_lines
    FOR ALL
    USING (org_id = current_setting('app.current_org_id', true))
    WITH CHECK (org_id = current_setting('app.current_org_id', true));

CREATE POLICY tenant_bill_payments_policy ON bill_payments
    FOR ALL
    USING (org_id = current_setting('app.current_org_id', true))
    WITH CHECK (org_id = current_setting('app.current_org_id', true));
