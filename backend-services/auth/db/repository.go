package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// User represents the persistent user structure.
type User struct {
	ID           string    `db:"id"`
	Email        string    `db:"email"`
	PasswordHash string    `db:"password_hash"`
	CreatedAt    time.Time `db:"created_at"`
}

// Organization represents the persistent tenant context.
type Organization struct {
	ID        string    `db:"id"`
	Name      string    `db:"name"`
	CreatedAt time.Time `db:"created_at"`
}

// Membership represents the user-tenant association.
type Membership struct {
	OrgID     string    `db:"org_id"`
	UserID    string    `db:"user_id"`
	Role      string    `db:"role"`
	CreatedAt time.Time `db:"created_at"`
}

// AuthRepository defines database interactions for authentication and registration.
type AuthRepository interface {
	// CreateUser persists a user with email and hashed password.
	CreateUser(ctx context.Context, email, passwordHash string) (*User, error)

	// CreateOrganization persists a tenant organization profile.
	CreateOrganization(ctx context.Context, name string) (*Organization, error)

	// CreateMembership links a user to an organization with a specific role.
	CreateMembership(ctx context.Context, orgID, userID, role string) (*Membership, error)

	// RegisterTenant handles user, organization, and membership creation in a single transaction.
	RegisterTenant(ctx context.Context, email, passwordHash, orgName string) (*User, *Organization, error)

	// GetUserByEmail locates a user profile using their email address.
	GetUserByEmail(ctx context.Context, email string) (*User, error)

	// GetUserMemberships retrieves all tenant affiliations for a given user.
	GetUserMemberships(ctx context.Context, userID string) ([]*Membership, error)

	// VerifyMembership validates that a user is affiliated with the target organization.
	VerifyMembership(ctx context.Context, userID, orgID string) (*Membership, error)

	// DeleteTenant deletes user, organization, and memberships to clean up state on failure.
	DeleteTenant(ctx context.Context, userID, orgID string) error
}

// PostgresAuthRepository implements the AuthRepository interface.
type PostgresAuthRepository struct {
	db *sql.DB
}

// NewPostgresAuthRepository creates a new Postgres repository instance.
func NewPostgresAuthRepository(db *sql.DB) AuthRepository {
	return &PostgresAuthRepository{db: db}
}

// CreateUser persists a user with email and hashed password.
func (r *PostgresAuthRepository) CreateUser(ctx context.Context, email, passwordHash string) (*User, error) {
	var user User
	err := r.db.QueryRowContext(ctx,
		"INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id, email, password_hash, created_at",
		email, passwordHash,
	).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// CreateOrganization persists a tenant organization profile.
func (r *PostgresAuthRepository) CreateOrganization(ctx context.Context, name string) (*Organization, error) {
	var org Organization
	err := r.db.QueryRowContext(ctx,
		"INSERT INTO organizations (name) VALUES ($1) RETURNING id, name, created_at",
		name,
	).Scan(&org.ID, &org.Name, &org.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &org, nil
}

// CreateMembership links a user to an organization with a specific role.
func (r *PostgresAuthRepository) CreateMembership(ctx context.Context, orgID, userID, role string) (*Membership, error) {
	var m Membership
	err := r.db.QueryRowContext(ctx,
		"INSERT INTO memberships (org_id, user_id, role) VALUES ($1, $2, $3) RETURNING org_id, user_id, role, created_at",
		orgID, userID, role,
	).Scan(&m.OrgID, &m.UserID, &m.Role, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// RegisterTenant handles user, organization, and membership creation in a single transaction.
func (r *PostgresAuthRepository) RegisterTenant(ctx context.Context, email, passwordHash, orgName string) (*User, *Organization, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()

	var user User
	err = tx.QueryRowContext(ctx,
		"INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id, email, password_hash, created_at",
		email, passwordHash,
	).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.CreatedAt)
	if err != nil {
		return nil, nil, err
	}

	var org Organization
	err = tx.QueryRowContext(ctx,
		"INSERT INTO organizations (name) VALUES ($1) RETURNING id, name, created_at",
		orgName,
	).Scan(&org.ID, &org.Name, &org.CreatedAt)
	if err != nil {
		return nil, nil, err
	}

	_, err = tx.ExecContext(ctx,
		"INSERT INTO memberships (org_id, user_id, role) VALUES ($1, $2, $3)",
		org.ID, user.ID, "admin",
	)
	if err != nil {
		return nil, nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}

	return &user, &org, nil
}

// GetUserByEmail locates a user profile using their email address.
func (r *PostgresAuthRepository) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	var user User
	err := r.db.QueryRowContext(ctx,
		"SELECT id, email, password_hash, created_at FROM users WHERE email = $1",
		email,
	).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &user, nil
}

// GetUserMemberships retrieves all tenant affiliations for a given user.
func (r *PostgresAuthRepository) GetUserMemberships(ctx context.Context, userID string) ([]*Membership, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT org_id, user_id, role, created_at FROM memberships WHERE user_id = $1",
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var memberships []*Membership
	for rows.Next() {
		var m Membership
		if err := rows.Scan(&m.OrgID, &m.UserID, &m.Role, &m.CreatedAt); err != nil {
			return nil, err
		}
		memberships = append(memberships, &m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return memberships, nil
}

// VerifyMembership validates that a user is affiliated with the target organization.
func (r *PostgresAuthRepository) VerifyMembership(ctx context.Context, userID, orgID string) (*Membership, error) {
	var m Membership
	err := r.db.QueryRowContext(ctx,
		"SELECT org_id, user_id, role, created_at FROM memberships WHERE user_id = $1 AND org_id = $2",
		userID, orgID,
	).Scan(&m.OrgID, &m.UserID, &m.Role, &m.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

// DeleteTenant deletes user, organization, and memberships to clean up state on failure.
func (r *PostgresAuthRepository) DeleteTenant(ctx context.Context, userID, orgID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Delete membership explicitly
	_, err = tx.ExecContext(ctx, "DELETE FROM memberships WHERE user_id = $1 AND org_id = $2", userID, orgID)
	if err != nil {
		return err
	}

	// Delete organization
	_, err = tx.ExecContext(ctx, "DELETE FROM organizations WHERE id = $1", orgID)
	if err != nil {
		return err
	}

	// Delete user
	_, err = tx.ExecContext(ctx, "DELETE FROM users WHERE id = $1", userID)
	if err != nil {
		return err
	}

	return tx.Commit()
}

