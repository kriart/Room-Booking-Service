package auth

import (
	"strings"
	"testing"
	"time"
)

func TestJWTManagerIssueAndParse(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 5, 12, 0, 0, 0, time.UTC)
	manager := NewJWTManager("secret")

	token, err := manager.Issue(Claims{UserID: "user-1", Role: "admin"}, now, time.Hour)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	claims, err := manager.Parse(token, now.Add(30*time.Minute))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if claims.UserID != "user-1" || claims.Role != "admin" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestJWTManagerParseRejectsExpiredToken(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 5, 12, 0, 0, 0, time.UTC)
	manager := NewJWTManager("secret")

	token, err := manager.Issue(Claims{UserID: "user-1", Role: "user"}, now, time.Minute)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	if _, err := manager.Parse(token, now.Add(2*time.Minute)); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expected expired token error, got %v", err)
	}
}

func TestJWTManagerParseRejectsInvalidSignature(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 5, 12, 0, 0, 0, time.UTC)
	token, err := NewJWTManager("secret-a").Issue(Claims{UserID: "user-1", Role: "user"}, now, time.Hour)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	if _, err := NewJWTManager("secret-b").Parse(token, now); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("expected signature error, got %v", err)
	}
}
