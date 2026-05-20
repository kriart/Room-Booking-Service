package handlers

import (
	"encoding/json"
	"net/http"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/http/dto"
	"room-booking-service/internal/service"
)

type SchedulesHandler struct {
	service service.ScheduleService
}

func NewSchedulesHandler(service service.ScheduleService) SchedulesHandler {
	return SchedulesHandler{service: service}
}

// Create godoc
// @Summary Create room schedule
// @Produce json
// @Accept json
// @Security BearerAuth
// @Param roomId path string true "Room ID"
// @Param request body dto.CreateScheduleRequest true "Schedule payload"
// @Success 201 {object} dto.ScheduleResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /rooms/{roomId}/schedule/create [post]
func (h SchedulesHandler) Create(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeDomainError(w, domain.ErrUnauthorized)
		return
	}

	var request dto.CreateScheduleRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeDomainError(w, domain.NewAPIError(400, "INVALID_REQUEST", "invalid request body"))
		return
	}

	schedule, err := h.service.Create(r.Context(), claims, r.PathValue("roomId"), service.CreateScheduleInput{
		RoomID:     request.RoomID,
		DaysOfWeek: request.DaysOfWeek,
		StartTime:  request.StartTime,
		EndTime:    request.EndTime,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, dto.ScheduleResponse{Schedule: schedule})
}
