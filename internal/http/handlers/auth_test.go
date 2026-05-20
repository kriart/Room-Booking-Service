package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/service"
)

func TestDummyLoginReturnsToken(t *testing.T) {
	t.Parallel()

	handler := NewAuthHandler(auth.NewJWTManager("secret"), service.AuthService{})
	body := bytes.NewBufferString(`{"role":"user"}`)
	request := httptest.NewRequest(http.MethodPost, "/dummyLogin", body)
	recorder := httptest.NewRecorder()

	handler.DummyLogin(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response["token"] == "" {
		t.Fatal("expected token to be present")
	}
}

func TestDummyLoginRejectsInvalidRole(t *testing.T) {
	t.Parallel()

	handler := NewAuthHandler(auth.NewJWTManager("secret"), service.AuthService{})
	body := bytes.NewBufferString(`{"role":"manager"}`)
	request := httptest.NewRequest(http.MethodPost, "/dummyLogin", body)
	recorder := httptest.NewRecorder()

	handler.DummyLogin(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestDummyLoginRejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	handler := NewAuthHandler(auth.NewJWTManager("secret"), service.AuthService{})
	request := httptest.NewRequest(http.MethodPost, "/dummyLogin", bytes.NewBufferString(`{"role"`))
	recorder := httptest.NewRecorder()

	handler.DummyLogin(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestLoginRejectsInvalidJSONAsUnauthorized(t *testing.T) {
	t.Parallel()

	handler := NewAuthHandler(auth.NewJWTManager("secret"), service.AuthService{})
	request := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(`{"email":`))
	recorder := httptest.NewRecorder()

	handler.Login(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}
