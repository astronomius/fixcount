package domain

import (
	"testing"
	"time"
)

func TestHashAndComparePassword(t *testing.T) {
	mgr := NewBcryptHMACCryptoManager("super-secret", 15*time.Minute, 4) // Low cost for fast unit tests

	password := "correcthorsebatterystaple"

	// Hashing Isolation: Identical passwords hashed consecutively produce distinct outputs (salting)
	hash1, err := mgr.HashPassword(password)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	hash2, err := mgr.HashPassword(password)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	if hash1 == hash2 {
		t.Errorf("hashes should be different due to random salting")
	}

	// Verification Integrity: Correct password matches, wrong password fails
	err = mgr.ComparePassword(hash1, password)
	if err != nil {
		t.Errorf("expected correct password to match, got err: %v", err)
	}

	err = mgr.ComparePassword(hash1, "wrongpassword")
	if err == nil {
		t.Errorf("expected wrong password to fail verification, but it passed")
	}
}

func TestGenerateAndValidateJWT(t *testing.T) {
	mgr := NewBcryptHMACCryptoManager("super-secret", 15*time.Minute, 4)

	userID := "user-123"
	orgID := "org-456"
	role := "admin"

	token, err := mgr.GenerateJWT(userID, orgID, role)
	if err != nil {
		t.Fatalf("failed to generate JWT: %v", err)
	}

	claims, err := mgr.ValidateJWT(token)
	if err != nil {
		t.Fatalf("failed to validate JWT: %v", err)
	}

	if claims.UserID != userID {
		t.Errorf("expected user ID %q, got %q", userID, claims.UserID)
	}
	if claims.OrgID != orgID {
		t.Errorf("expected org ID %q, got %q", orgID, claims.OrgID)
	}
	if claims.Role != role {
		t.Errorf("expected role %q, got %q", role, claims.Role)
	}
}

func TestJWTExpiration(t *testing.T) {
	// 1 second duration
	mgr := NewBcryptHMACCryptoManager("super-secret", -1*time.Second, 4)

	token, err := mgr.GenerateJWT("u", "o", "r")
	if err != nil {
		t.Fatalf("failed to generate JWT: %v", err)
	}

	_, err = mgr.ValidateJWT(token)
	if err != ErrExpiredToken {
		t.Errorf("expected error %v, got %v", ErrExpiredToken, err)
	}
}

func TestJWTSignatureTampering(t *testing.T) {
	mgr := NewBcryptHMACCryptoManager("super-secret", 15*time.Minute, 4)

	token, err := mgr.GenerateJWT("u", "o", "r")
	if err != nil {
		t.Fatalf("failed to generate JWT: %v", err)
	}

	// Tamper with the token by changing the last character of the signature
	tamperedToken := token
	if len(token) > 0 {
		lastChar := token[len(token)-1]
		newChar := 'a'
		if lastChar == 'a' {
			newChar = 'b'
		}
		tamperedToken = token[:len(token)-1] + string(newChar)
	}

	_, err = mgr.ValidateJWT(tamperedToken)
	if err != ErrInvalidToken {
		t.Errorf("expected error %v for tampered token, got %v", ErrInvalidToken, err)
	}
}
