-- Down Migration: 000004_enable_rls.down.sql
DROP POLICY IF EXISTS tenant_entry_lines_policy ON entry_lines;
DROP POLICY IF EXISTS tenant_journal_entries_policy ON journal_entries;

ALTER TABLE entry_lines NO FORCE ROW LEVEL SECURITY;
ALTER TABLE entry_lines DISABLE ROW LEVEL SECURITY;

ALTER TABLE journal_entries NO FORCE ROW LEVEL SECURITY;
ALTER TABLE journal_entries DISABLE ROW LEVEL SECURITY;
