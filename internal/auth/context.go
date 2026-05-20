package auth

import "context"

type contextKey string

const claimsContextKey contextKey = "auth_claims"

type Claims struct {
	UserID string
	Role   string
}

func WithClaims(ctx context.Context, claims Claims) context.Context {
	return context.WithValue(ctx, claimsContextKey, claims)
}

func ClaimsFromContext(ctx context.Context) (Claims, bool) {
	claims, ok := ctx.Value(claimsContextKey).(Claims)
	return claims, ok
}
