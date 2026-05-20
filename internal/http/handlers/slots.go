package handlers

import (
	"net/http"
	"time"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/http/dto"
	"room-booking-service/internal/service"
)

type SlotsHandler struct {
	service service.SlotService
}

func NewSlotsHandler(service service.SlotService) SlotsHandler {
	return SlotsHandler{service: service}
}

// List godoc
// @Summary List available slots
// @Produce json
// @Security BearerAuth
// @Param roomId path string true "Room ID"
// @Param date query string true "Date in YYYY-MM-DD"
// @Success 200 {object} dto.SlotsResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /rooms/{roomId}/slots/list [get]
func (h SlotsHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeDomainError(w, domain.ErrUnauthorized)
		return
	}

	dateValue := r.URL.Query().Get("date")
	if dateValue == "" {
		writeDomainError(w, domain.NewAPIError(400, "INVALID_REQUEST", "date query parameter is required"))
		return
	}

	date, err := time.Parse("2006-01-02", dateValue)
	if err != nil {
		writeDomainError(w, domain.NewAPIError(400, "INVALID_REQUEST", "date must be in YYYY-MM-DD format"))
		return
	}

	slots, err := h.service.ListAvailable(r.Context(), claims, r.PathValue("roomId"), date.UTC())
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, dto.SlotsResponse{Slots: slots})
}
