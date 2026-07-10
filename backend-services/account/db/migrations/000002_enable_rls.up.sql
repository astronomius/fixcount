-- Up Migration: 000002_enable_rls.up.sql

-- Enable and Force RLS on accounts
ALTER TABLE accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE accounts FORCE ROW LEVEL SECURITY;

-- Create policy evaluating the session setting "app.current_org_id"
CREATE POLICY tenant_accounts_policy ON accounts
FOR ALL
USING (org_id = current_setting('app.current_org_id', true))
WITH CHECK (org_id = current_setting('app.current_org_id', true));
