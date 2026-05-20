package handlers

import (
	"encoding/json"
	"net/http"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/http/dto"
	"room-booking-service/internal/service"
)

type RoomsHandler struct {
	service service.RoomService
}

func NewRoomsHandler(service service.RoomService) RoomsHandler {
	return RoomsHandler{service: service}
}

// List godoc
// @Summary List rooms
// @Produce json
// @Security BearerAuth
// @Success 200 {object} dto.RoomsResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /rooms/list [get]
func (h RoomsHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeDomainError(w, domain.ErrUnauthorized)
		return
	}

	rooms, err := h.service.List(r.Context(), claims)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, dto.RoomsResponse{Rooms: rooms})
}

// Create godoc
// @Summary Create room
// @Produce json
// @Accept json
// @Security BearerAuth
// @Param request body dto.CreateRoomRequest true "Room payload"
// @Success 201 {object} dto.RoomResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /rooms/create [post]
func (h RoomsHandler) Create(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeDomainError(w, domain.ErrUnauthorized)
		return
	}

	var request dto.CreateRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeDomainError(w, domain.NewAPIError(400, "INVALID_REQUEST", "invalid request body"))
		return
	}

	room, err := h.service.Create(r.Context(), claims, service.CreateRoomInput{
		Name:        request.Name,
		Description: request.Description,
		Capacity:    request.Capacity,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, dto.RoomResponse{Room: room})
}
