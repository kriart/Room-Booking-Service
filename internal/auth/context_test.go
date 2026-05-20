package auth

import (
	"context"
	"testing"
)

func TestWithClaimsRoundTrip(t *testing.T) {
	t.Parallel()

	claims := Claims{UserID: "user-1", Role: "user"}
	ctx := WithClaims(context.Background(), claims)

	got, ok := ClaimsFromContext(ctx)
	if !ok {
		t.Fatal("expected claims in context")
	}
	if got != claims {
		t.Fatalf("claims = %+v, want %+v", got, claims)
	}
}

func TestClaimsFromContextMissing(t *testing.T) {
	t.Parallel()

	if _, ok := ClaimsFromContext(context.Background()); ok {
		t.Fatal("expected no claims in context")
	}
}
