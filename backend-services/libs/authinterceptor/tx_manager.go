package authinterceptor

import (
	"context"
	"database/sql"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// TransactionManager handles RLS transaction scoping and execution.
type TransactionManager struct {
	db *sql.DB
}

// NewTransactionManager returns a transaction execution manager.
func NewTransactionManager(db *sql.DB) *TransactionManager {
	return &TransactionManager{db: db}
}

// ExecuteInTx wraps query blocks within a tenant-scoped SQL transaction.
// It retrieves the org_id from the context, binds it locally, and handles commits/rollbacks.
func (tm *TransactionManager) ExecuteInTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	orgID, ok := OrgIDFromContext(ctx)
	if !ok || orgID == "" {
		return status.Errorf(codes.Unauthenticated, "missing tenant context in database transaction")
	}

	tx, err := tm.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to initiate database transaction: %w", err)
	}

	// Recovery safeguard to roll back if a panic occurs in downstream callback logic
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()

	// Bind tenant variable. Scoped locally to this transaction, preventing pool leaks.
	_, err = tx.ExecContext(ctx, "SELECT set_config('app.current_org_id', $1, true)", orgID)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("failed to bind database tenant session context: %w", err)
	}

	// Execute transaction queries
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}

	// Commit if execution succeeded
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}
