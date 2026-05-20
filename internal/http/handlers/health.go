package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"room-booking-service/internal/domain"
)

type HealthHandler struct{}

type infoResponse struct {
	Status string `json:"status"`
}

type errorResponse struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func NewHealthHandler() HealthHandler {
	return HealthHandler{}
}

// Root godoc
// @Summary Health check
// @Success 200 {string} string "ok"
// @Router / [get]
func (h HealthHandler) Root(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

// Info godoc
// @Summary Service info
// @Produce json
// @Success 200 {object} infoResponse
// @Router /_info [get]
func (h HealthHandler) Info(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, infoResponse{Status: "ok"})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{
		Error: errorBody{Code: code, Message: message},
	})
}

func writeDomainError(w http.ResponseWriter, err *domain.APIError) {
	writeError(w, err.Status, err.Code, err.Message)
}

func writeServiceError(w http.ResponseWriter, err error) {
	var apiError *domain.APIError
	if errors.As(err, &apiError) {
		writeDomainError(w, apiError)
		return
	}

	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
}
