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
