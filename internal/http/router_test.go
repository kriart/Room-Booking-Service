package http

import (
	stdhttp "net/http"
	"net/http/httptest"
	"testing"
)

func TestNewRouterHealthEndpoints(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{JWTSecret: "secret"})

	rootRecorder := httptest.NewRecorder()
	router.ServeHTTP(rootRecorder, httptest.NewRequest(stdhttp.MethodGet, "/", nil))
	if rootRecorder.Code != stdhttp.StatusOK {
		t.Fatalf("root status = %d, want %d", rootRecorder.Code, stdhttp.StatusOK)
	}

	infoRecorder := httptest.NewRecorder()
	router.ServeHTTP(infoRecorder, httptest.NewRequest(stdhttp.MethodGet, "/_info", nil))
	if infoRecorder.Code != stdhttp.StatusOK {
		t.Fatalf("info status = %d, want %d", infoRecorder.Code, stdhttp.StatusOK)
	}
	if infoRecorder.Header().Get("X-Request-ID") == "" {
		t.Fatal("expected X-Request-ID header")
	}
}

func TestNewRouterProtectedEndpointRequiresAuth(t *testing.T) {
	t.Parallel()

	router := NewRouter(Dependencies{JWTSecret: "secret"})
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, httptest.NewRequest(stdhttp.MethodGet, "/rooms/list", nil))

	if recorder.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, stdhttp.StatusUnauthorized)
	}
}
