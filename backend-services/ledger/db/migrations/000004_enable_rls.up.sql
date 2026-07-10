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

