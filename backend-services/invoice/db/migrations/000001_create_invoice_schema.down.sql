-- Down Migration: 000001_create_invoice_schema.down.sql

DROP POLICY IF EXISTS tenant_invoice_payments_policy ON invoice_payments;
DROP POLICY IF EXISTS tenant_invoice_lines_policy ON invoice_lines;
DROP POLICY IF EXISTS tenant_invoices_policy ON invoices;

ALTER TABLE invoice_payments DISABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_lines DISABLE ROW LEVEL SECURITY;
ALTER TABLE invoices DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS invoice_payments;
DROP TABLE IF EXISTS invoice_lines;
DROP TABLE IF EXISTS invoices;
