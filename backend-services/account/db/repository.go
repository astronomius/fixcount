package db

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

// AccountRepository manages database transactions and queries for accounts.
type AccountRepository interface {
	// CreateAccount persists a new account record into the database.
	CreateAccount(ctx context.Context, account *pb.Account) (*pb.Account, error)

	// GetAccount retrieves a specific account by its primary key.
	GetAccount(ctx context.Context, orgID string, id string) (*pb.Account, error)

	// GetAccountByCode retrieves a specific account by its unique organization code.
	GetAccountByCode(ctx context.Context, orgID string, code string) (*pb.Account, error)

	// UpdateAccount updates account details (name, code, type, parent_id) in the database.
	UpdateAccount(ctx context.Context, account *pb.Account) (*pb.Account, error)

	// DeleteAccount deletes an account. Expects SQL FOREIGN KEY RESTRICT constraint to block if sub-accounts exist.
	DeleteAccount(ctx context.Context, orgID string, id string) error

	// ListAccounts retrieves a list of accounts filtered by tenant, optionally filtered by type.
	ListAccounts(ctx context.Context, orgID string, typeFilter pb.AccountType) ([]*pb.Account, error)

	// HasAccounts checks if any accounts exist for an organization (used for idempotent seeding).
	HasAccounts(ctx context.Context, orgID string) (bool, error)

	// SeedAccounts writes a list of accounts inside a single atomic transaction.
	SeedAccounts(ctx context.Context, orgID string, accounts []*pb.Account) error

	// CheckCycle executes the recursive CTE query to detect circular dependency loops.
	// Returns true if setting parentID as parent of childID creates a circular relationship.
	CheckCycle(ctx context.Context, proposedParentID string, childID string) (bool, error)

	// HasChildren checks if an account has child sub-accounts in the database.
	HasChildren(ctx context.Context, orgID string, parentID string) (bool, error)
}

// PostgresAccountRepository implements AccountRepository using pg connection.
type PostgresAccountRepository struct {
	db        *sql.DB
	txManager *authinterceptor.TransactionManager
}

// NewPostgresAccountRepository wraps the database connection pool in a repository struct.
func NewPostgresAccountRepository(db *sql.DB) AccountRepository {
	return &PostgresAccountRepository{
		db:        db,
		txManager: authinterceptor.NewTransactionManager(db),
	}
}

// CreateAccount persists a new account record into the database.
func (r *PostgresAccountRepository) CreateAccount(ctx context.Context, account *pb.Account) (*pb.Account, error) {
	if _, ok := authinterceptor.OrgIDFromContext(ctx); !ok {
		ctx = authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{OrgId: account.OrgId})
	}
	if account.Id == "" {
		account.Id = uuid.New().String()
	}
	var parentID interface{}
	if account.ParentId != "" {
		parentID = account.ParentId
	}
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		query := `INSERT INTO accounts (id, org_id, code, name, type, parent_id, created_at, updated_at) 
		          VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())`
		_, err := tx.ExecContext(ctx, query, account.Id, account.OrgId, account.Code, account.Name, int(account.Type), parentID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return account, nil
}

// GetAccount retrieves a specific account by its primary key.
func (r *PostgresAccountRepository) GetAccount(ctx context.Context, orgID string, id string) (*pb.Account, error) {
	if _, ok := authinterceptor.OrgIDFromContext(ctx); !ok {
		ctx = authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{OrgId: orgID})
	}
	var acc pb.Account
	var parentID sql.NullString
	var accountType int
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		query := `SELECT id, org_id, code, name, type, parent_id FROM accounts WHERE org_id = $1 AND id = $2`
		return tx.QueryRowContext(ctx, query, orgID, id).Scan(&acc.Id, &acc.OrgId, &acc.Code, &acc.Name, &accountType, &parentID)
	})
	if err != nil {
		return nil, err
	}
	acc.Type = pb.AccountType(accountType)
	if parentID.Valid {
		acc.ParentId = parentID.String
	}
	return &acc, nil
}

// GetAccountByCode retrieves a specific account by its unique organization code.
func (r *PostgresAccountRepository) GetAccountByCode(ctx context.Context, orgID string, code string) (*pb.Account, error) {
	if _, ok := authinterceptor.OrgIDFromContext(ctx); !ok {
		ctx = authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{OrgId: orgID})
	}
	var acc pb.Account
	var parentID sql.NullString
	var accountType int
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		query := `SELECT id, org_id, code, name, type, parent_id FROM accounts WHERE org_id = $1 AND code = $2`
		return tx.QueryRowContext(ctx, query, orgID, code).Scan(&acc.Id, &acc.OrgId, &acc.Code, &acc.Name, &accountType, &parentID)
	})
	if err != nil {
		return nil, err
	}
	acc.Type = pb.AccountType(accountType)
	if parentID.Valid {
		acc.ParentId = parentID.String
	}
	return &acc, nil
}

var (
	ErrCircularDependency   = errors.New("account validation failed: circular parent-child relationship detected")
	ErrParentTenantMismatch = errors.New("account validation failed: parent account belongs to a different organization")
	ErrParentTypeMismatch   = errors.New("account validation failed: sub-account type must match parent account type")
)

// UpdateAccount updates account details (name, code, type, parent_id) in the database.
func (r *PostgresAccountRepository) UpdateAccount(ctx context.Context, account *pb.Account) (*pb.Account, error) {
	if _, ok := authinterceptor.OrgIDFromContext(ctx); !ok {
		ctx = authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{OrgId: account.OrgId})
	}
	var parentID interface{}
	if account.ParentId != "" {
		parentID = account.ParentId
	}
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		if account.ParentId != "" {
			// Lock child and proposed parent rows using sorted ID to prevent deadlocks
			var qLock string
			if account.Id < account.ParentId {
				qLock = `SELECT id, org_id, type FROM accounts WHERE org_id = $1 AND id IN ($2, $3) ORDER BY id FOR UPDATE`
			} else {
				qLock = `SELECT id, org_id, type FROM accounts WHERE org_id = $1 AND id IN ($3, $2) ORDER BY id FOR UPDATE`
			}

			rows, err := tx.QueryContext(ctx, qLock, account.OrgId, account.Id, account.ParentId)
			if err != nil {
				return err
			}
			defer rows.Close()

			var parentFound bool
			var childFound bool
			for rows.Next() {
				var id, orgId string
				var accType int
				if err := rows.Scan(&id, &orgId, &accType); err != nil {
					return err
				}
				if id == account.Id {
					childFound = true
				}
				if id == account.ParentId {
					parentFound = true
					if orgId != account.OrgId {
						return ErrParentTenantMismatch
					}
					if pb.AccountType(accType) != account.Type {
						return ErrParentTypeMismatch
					}
				}
			}
			if err := rows.Err(); err != nil {
				return err
			}

			if !parentFound {
				return ErrParentTenantMismatch
			}
			if !childFound {
				return sql.ErrNoRows
			}

			// Perform cycle check in-transaction
			queryCycle := `
				WITH RECURSIVE ancestors AS (
					SELECT id, parent_id, org_id, 1 AS depth
					FROM accounts
					WHERE id = $1
					UNION ALL
					SELECT a.id, a.parent_id, a.org_id, an.depth + 1
					FROM accounts a
					INNER JOIN ancestors an ON a.id = an.parent_id
					WHERE an.depth < 100
				)
				SELECT EXISTS (
					SELECT 1 FROM ancestors WHERE id = $2
				) AS is_circular;
			`
			var isCircular bool
			err = tx.QueryRowContext(ctx, queryCycle, account.ParentId, account.Id).Scan(&isCircular)
			if err != nil {
				return err
			}
			if isCircular {
				return ErrCircularDependency
			}
		} else {
			// Lock child row only
			qLock := `SELECT id FROM accounts WHERE org_id = $1 AND id = $2 FOR UPDATE`
			var id string
			err := tx.QueryRowContext(ctx, qLock, account.OrgId, account.Id).Scan(&id)
			if err != nil {
				return err
			}
		}

		query := `UPDATE accounts SET code = $1, name = $2, type = $3, parent_id = $4, updated_at = NOW() 
		          WHERE org_id = $5 AND id = $6`
		res, err := tx.ExecContext(ctx, query, account.Code, account.Name, int(account.Type), parentID, account.OrgId, account.Id)
		if err != nil {
			return err
		}
		rows, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if rows == 0 {
			return sql.ErrNoRows
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return account, nil
}

// DeleteAccount deletes an account. Expects SQL FOREIGN KEY RESTRICT constraint to block if sub-accounts exist.
func (r *PostgresAccountRepository) DeleteAccount(ctx context.Context, orgID string, id string) error {
	if _, ok := authinterceptor.OrgIDFromContext(ctx); !ok {
		ctx = authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{OrgId: orgID})
	}
	return r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		query := `DELETE FROM accounts WHERE org_id = $1 AND id = $2`
		res, err := tx.ExecContext(ctx, query, orgID, id)
		if err != nil {
			return err
		}
		rows, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if rows == 0 {
			return sql.ErrNoRows
		}
		return nil
	})
}

// ListAccounts retrieves a list of accounts filtered by tenant, optionally filtered by type.
func (r *PostgresAccountRepository) ListAccounts(ctx context.Context, orgID string, typeFilter pb.AccountType) ([]*pb.Account, error) {
	if _, ok := authinterceptor.OrgIDFromContext(ctx); !ok {
		ctx = authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{OrgId: orgID})
	}
	var accounts []*pb.Account
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		var query string
		var rows *sql.Rows
		var err error

		if typeFilter == pb.AccountType_ACCOUNT_TYPE_UNSPECIFIED {
			query = `SELECT id, org_id, code, name, type, parent_id FROM accounts WHERE org_id = $1 ORDER BY code ASC`
			rows, err = tx.QueryContext(ctx, query, orgID)
		} else {
			query = `SELECT id, org_id, code, name, type, parent_id FROM accounts WHERE org_id = $1 AND type = $2 ORDER BY code ASC`
			rows, err = tx.QueryContext(ctx, query, orgID, int(typeFilter))
		}

		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var acc pb.Account
			var parentID sql.NullString
			var accountType int
			if err := rows.Scan(&acc.Id, &acc.OrgId, &acc.Code, &acc.Name, &accountType, &parentID); err != nil {
				return err
			}
			acc.Type = pb.AccountType(accountType)
			if parentID.Valid {
				acc.ParentId = parentID.String
			}
			accounts = append(accounts, &acc)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return accounts, nil
}

// HasAccounts checks if any accounts exist for an organization (used for idempotent seeding).
func (r *PostgresAccountRepository) HasAccounts(ctx context.Context, orgID string) (bool, error) {
	if _, ok := authinterceptor.OrgIDFromContext(ctx); !ok {
		ctx = authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{OrgId: orgID})
	}
	var exists bool
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		query := `SELECT EXISTS(SELECT 1 FROM accounts WHERE org_id = $1)`
		return tx.QueryRowContext(ctx, query, orgID).Scan(&exists)
	})
	return exists, err
}

// SeedAccounts writes a list of accounts inside a single atomic transaction.
func (r *PostgresAccountRepository) SeedAccounts(ctx context.Context, orgID string, accounts []*pb.Account) error {
	if _, ok := authinterceptor.OrgIDFromContext(ctx); !ok {
		ctx = authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{OrgId: orgID})
	}
	return r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		query := `INSERT INTO accounts (id, org_id, code, name, type, parent_id, created_at, updated_at) 
		          VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		          ON CONFLICT (org_id, code) DO NOTHING`
		stmt, err := tx.PrepareContext(ctx, query)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, acc := range accounts {
			var parentID interface{}
			if acc.ParentId != "" {
				parentID = acc.ParentId
			}
			_, err := stmt.ExecContext(ctx, acc.Id, orgID, acc.Code, acc.Name, int(acc.Type), parentID)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// CheckCycle executes the recursive CTE query to detect circular dependency loops.
// Returns true if setting parentID as parent of childID creates a circular relationship.
func (r *PostgresAccountRepository) CheckCycle(ctx context.Context, proposedParentID string, childID string) (bool, error) {
	if proposedParentID == "" || childID == "" {
		return false, nil
	}
	var isCircular bool
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		query := `
			WITH RECURSIVE ancestors AS (
				-- Anchor Member: Select the proposed parent account (P)
				SELECT id, parent_id, org_id, 1 AS depth
				FROM accounts
				WHERE id = $1
				
				UNION ALL
				
				-- Recursive Member: Traverse upwards to select parent of currently selected ancestor
				SELECT a.id, a.parent_id, a.org_id, an.depth + 1
				FROM accounts a
				INNER JOIN ancestors an ON a.id = an.parent_id
				WHERE an.depth < 100
			)
			SELECT EXISTS (
				-- Detect if the child ID (X) is in the ancestor chain
				SELECT 1 
				FROM ancestors 
				WHERE id = $2
			) AS is_circular;
		`
		return tx.QueryRowContext(ctx, query, proposedParentID, childID).Scan(&isCircular)
	})
	return isCircular, err
}

// HasChildren checks if an account has child sub-accounts in the database.
func (r *PostgresAccountRepository) HasChildren(ctx context.Context, orgID string, parentID string) (bool, error) {
	if _, ok := authinterceptor.OrgIDFromContext(ctx); !ok {
		ctx = authinterceptor.ContextWithOrgContext(ctx, &pb.OrgContext{OrgId: orgID})
	}
	var exists bool
	err := r.txManager.ExecuteInTx(ctx, func(tx *sql.Tx) error {
		query := `SELECT EXISTS(SELECT 1 FROM accounts WHERE org_id = $1 AND parent_id = $2)`
		return tx.QueryRowContext(ctx, query, orgID, parentID).Scan(&exists)
	})
	return exists, err
}
