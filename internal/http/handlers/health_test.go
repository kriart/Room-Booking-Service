package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"room-booking-service/internal/domain"
)

func TestHealthHandlerRoot(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	NewHealthHandler().Root(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if strings.TrimSpace(recorder.Body.String()) != "ok" {
		t.Fatalf("body = %q, want ok", recorder.Body.String())
	}
}

func TestHealthHandlerInfo(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	NewHealthHandler().Info(recorder, httptest.NewRequest(http.MethodGet, "/_info", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if !strings.Contains(recorder.Body.String(), `"status":"ok"`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

func TestWriteServiceErrorAPIError(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	writeServiceError(recorder, domain.ErrForbidden)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestWriteServiceErrorInternalFallback(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	writeServiceError(recorder, errors.New("boom"))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	if !strings.Contains(recorder.Body.String(), "INTERNAL_ERROR") {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}
