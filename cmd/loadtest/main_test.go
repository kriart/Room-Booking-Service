package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPercentileHandlesEdges(t *testing.T) {
	t.Parallel()

	values := []time.Duration{time.Millisecond, 2 * time.Millisecond, 3 * time.Millisecond}
	if got := percentile(nil, 50); got != 0 {
		t.Fatalf("percentile(nil) = %s, want 0", got)
	}
	if got := percentile(values, 0); got != values[0] {
		t.Fatalf("p0 = %s, want %s", got, values[0])
	}
	if got := percentile(values, 100); got != values[len(values)-1] {
		t.Fatalf("p100 = %s, want %s", got, values[len(values)-1])
	}
}

func TestDoJSONSetsAuthHeaderAndDecodes(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token-1" {
			t.Fatalf("authorization = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"ok"}`))
	}))
	defer server.Close()

	var response tokenResponse
	if err := doJSON(server.Client(), http.MethodPost, server.URL, "token-1", map[string]string{"role": "user"}, &response); err != nil {
		t.Fatalf("doJSON() error = %v", err)
	}
	if response.Token != "ok" {
		t.Fatalf("token = %q, want ok", response.Token)
	}
}

func TestDummyLoginSuccess(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/dummyLogin" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"token":"dummy-token"}`))
	}))
	defer server.Close()

	token, err := dummyLogin(server.Client(), server.URL, "user")
	if err != nil {
		t.Fatalf("dummyLogin() error = %v", err)
	}
	if token != "dummy-token" {
		t.Fatalf("token = %q, want dummy-token", token)
	}
}

func TestPrepareScenarioSuccess(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/rooms/create":
			if r.Header.Get("Authorization") != "Bearer admin-token" {
				t.Fatalf("unexpected auth header: %q", r.Header.Get("Authorization"))
			}
			_, _ = w.Write([]byte(`{"room":{"id":"room-1"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/rooms/room-1/schedule/create":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	roomID, targetDate, err := prepareScenario(server.Client(), server.URL, "admin-token")
	if err != nil {
		t.Fatalf("prepareScenario() error = %v", err)
	}
	if roomID != "room-1" {
		t.Fatalf("roomID = %q, want room-1", roomID)
	}
	if _, err := time.Parse("2006-01-02", targetDate); err != nil {
		t.Fatalf("targetDate parse error = %v", err)
	}
}

func TestListSlotsRejectsUnexpectedStatus(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
	}))
	defer server.Close()

	if _, err := listSlots(server.Client(), server.URL, "token", "room-1", "2026-04-06"); err == nil {
		t.Fatal("expected error")
	}
}

func TestRunLoadCollectsResults(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rooms/room-1/slots/list" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"slots":[]}`))
			return
		}
		t.Fatalf("unexpected path: %s", r.URL.Path)
	}))
	defer server.Close()

	results := runLoad(server.Client(), server.URL, "token", "room-1", "2026-04-06", 20*time.Millisecond, 2)
	if len(results) == 0 {
		t.Fatal("expected at least one result")
	}
	for _, item := range results {
		if item.err != nil {
			t.Fatalf("unexpected result error: %v", item.err)
		}
	}
}

func TestPrintSummaryWritesExpectedFields(t *testing.T) {
	t.Parallel()

	oldStdout := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	os.Stdout = writer
	defer func() {
		os.Stdout = oldStdout
	}()

	printSummary([]result{
		{status: http.StatusOK, latency: 10 * time.Millisecond},
		{status: http.StatusOK, latency: 20 * time.Millisecond},
		{err: context.DeadlineExceeded, latency: 30 * time.Millisecond},
	}, time.Second)

	_ = writer.Close()
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}

	text := string(output)
	if !strings.Contains(text, "requests_total: 3") || !strings.Contains(text, "requests_failed: 1") {
		t.Fatalf("unexpected summary: %s", text)
	}
}

func TestDoJSONRejectsNon2xx(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusBadRequest)
	}))
	defer server.Close()

	err := doJSON(server.Client(), http.MethodGet, server.URL, "", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "status 400") {
		t.Fatalf("expected status error, got %v", err)
	}
}

func TestDoJSONSendsJSONBody(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["hello"] != "world" {
			t.Fatalf("unexpected payload: %+v", payload)
		}
		_, _ = fmt.Fprint(w, `{}`)
	}))
	defer server.Close()

	if err := doJSON(server.Client(), http.MethodPost, server.URL, "", map[string]string{"hello": "world"}, nil); err != nil {
		t.Fatalf("doJSON() error = %v", err)
	}
}
