-- Down Migration: 000002_enable_rls.down.sql
DROP POLICY IF EXISTS tenant_accounts_policy ON accounts;
ALTER TABLE accounts NO FORCE ROW LEVEL SECURITY;
ALTER TABLE accounts DISABLE ROW LEVEL SECURITY;
