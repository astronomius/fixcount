package domain

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidToken = errors.New("authentication token is invalid or tampered")
	ErrExpiredToken = errors.New("authentication token has expired")
)

// TokenClaims holds tenant context embedded inside the signed JWT.
type TokenClaims struct {
	UserID string `json:"user_id"`
	OrgID  string `json:"org_id"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

// CryptoManager defines utility boundaries for password hashing and JWT encoding.
type CryptoManager interface {
	// HashPassword encrypts a plain password text using bcrypt.
	HashPassword(password string) (string, error)

	// ComparePassword validates a plaintext password against a stored bcrypt hash.
	ComparePassword(hash, password string) error

	// GenerateJWT issues a new signed HMAC-SHA256 token scoped to the tenant.
	GenerateJWT(userID, orgID, role string) (string, error)

	// ValidateJWT decodes, verifies the signature/expiry, and returns claims.
	ValidateJWT(tokenStr string) (*TokenClaims, error)
}

// BcryptHMACCryptoManager implements the CryptoManager interface.
type BcryptHMACCryptoManager struct {
	jwtSecret     []byte
	tokenDuration time.Duration
	bcryptCost    int
}

// NewBcryptHMACCryptoManager returns a configured crypto manager instance.
func NewBcryptHMACCryptoManager(secret string, duration time.Duration, cost int) CryptoManager {
	return &BcryptHMACCryptoManager{
		jwtSecret:     []byte(secret),
		tokenDuration: duration,
		bcryptCost:    cost,
	}
}

// HashPassword encrypts a plain password text using bcrypt.
func (m *BcryptHMACCryptoManager) HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), m.bcryptCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// ComparePassword validates a plaintext password against a stored bcrypt hash.
func (m *BcryptHMACCryptoManager) ComparePassword(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

// GenerateJWT issues a new signed HMAC-SHA256 token scoped to the tenant.
func (m *BcryptHMACCryptoManager) GenerateJWT(userID, orgID, role string) (string, error) {
	claims := &TokenClaims{
		UserID: userID,
		OrgID:  orgID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(m.tokenDuration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.jwtSecret)
}

// ValidateJWT decodes, verifies the signature/expiry, and returns claims.
func (m *BcryptHMACCryptoManager) ValidateJWT(tokenStr string) (*TokenClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &TokenClaims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return m.jwtSecret, nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrInvalidToken
	}
	claims, ok := token.Claims.(*TokenClaims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}
	if claims.UserID == "" || claims.OrgID == "" {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
