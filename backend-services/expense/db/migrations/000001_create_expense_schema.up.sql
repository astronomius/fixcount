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
