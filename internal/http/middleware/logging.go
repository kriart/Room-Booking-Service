package middleware

import (
	"log"
	"net/http"
	"time"
)

func Logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("method=%s path=%s request_id=%s duration=%s", r.Method, r.URL.Path, GetRequestID(r.Context()), time.Since(startedAt))
	})
}
