package auth

import (
	"net/http"
	"strings"
	"time"
)

type Authenticator struct {
	manager JWTManager
}

func NewAuthenticator(manager JWTManager) Authenticator {
	return Authenticator{manager: manager}
}

func (a Authenticator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"UNAUTHORIZED","message":"missing bearer token"}}`))
			return
		}

		token := strings.TrimPrefix(header, "Bearer ")
		claims, err := a.manager.Parse(token, time.Now().UTC())
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"UNAUTHORIZED","message":"invalid token"}}`))
			return
		}

		next.ServeHTTP(w, r.WithContext(WithClaims(r.Context(), claims)))
	})
}
