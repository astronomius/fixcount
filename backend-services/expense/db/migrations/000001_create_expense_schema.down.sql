-- Down Migration: 000001_create_expense_schema.down.sql

DROP POLICY IF EXISTS tenant_bill_payments_policy ON bill_payments;
DROP POLICY IF EXISTS tenant_bill_lines_policy ON bill_lines;
DROP POLICY IF EXISTS tenant_bills_policy ON bills;

ALTER TABLE bill_payments DISABLE ROW LEVEL SECURITY;
ALTER TABLE bill_lines DISABLE ROW LEVEL SECURITY;
ALTER TABLE bills DISABLE ROW LEVEL SECURITY;

DROP TABLE IF EXISTS bill_payments;
DROP TABLE IF EXISTS bill_lines;
DROP TABLE IF EXISTS bills;
