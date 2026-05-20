package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/http/dto"
	"room-booking-service/internal/service"
)

type BookingsHandler struct {
	service service.BookingService
}

func NewBookingsHandler(service service.BookingService) BookingsHandler {
	return BookingsHandler{service: service}
}

// Create godoc
// @Summary Create booking
// @Produce json
// @Accept json
// @Security BearerAuth
// @Param request body dto.CreateBookingRequest true "Booking payload"
// @Success 201 {object} dto.BookingResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /bookings/create [post]
func (h BookingsHandler) Create(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeDomainError(w, domain.ErrUnauthorized)
		return
	}

	var request dto.CreateBookingRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeDomainError(w, domain.NewAPIError(400, "INVALID_REQUEST", "invalid request body"))
		return
	}

	booking, err := h.service.Create(r.Context(), claims, service.CreateBookingInput{
		SlotID:               request.SlotID,
		CreateConferenceLink: request.CreateConferenceLink,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, dto.BookingResponse{Booking: booking})
}

// Cancel godoc
// @Summary Cancel booking
// @Produce json
// @Security BearerAuth
// @Param bookingId path string true "Booking ID"
// @Success 200 {object} dto.BookingResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /bookings/{bookingId}/cancel [post]
func (h BookingsHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeDomainError(w, domain.ErrUnauthorized)
		return
	}

	booking, err := h.service.Cancel(r.Context(), claims, r.PathValue("bookingId"))
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, dto.BookingResponse{Booking: booking})
}

// ListMy godoc
// @Summary List current user bookings
// @Produce json
// @Security BearerAuth
// @Success 200 {object} dto.BookingsResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /bookings/my [get]
func (h BookingsHandler) ListMy(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeDomainError(w, domain.ErrUnauthorized)
		return
	}

	bookings, err := h.service.ListMy(r.Context(), claims)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, dto.BookingsResponse{Bookings: bookings})
}

// ListAll godoc
// @Summary List all bookings with pagination
// @Produce json
// @Security BearerAuth
// @Param page query int false "Page number"
// @Param pageSize query int false "Page size"
// @Success 200 {object} dto.PaginatedBookingsResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /bookings/list [get]
func (h BookingsHandler) ListAll(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeDomainError(w, domain.ErrUnauthorized)
		return
	}

	page := r.URL.Query().Get("page")
	pageSize := r.URL.Query().Get("pageSize")
	result, err := h.service.ListAll(r.Context(), claims, page, pageSize)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	parsedPage := 1
	parsedPageSize := 20
	if page != "" {
		parsedPage, _ = strconv.Atoi(page)
	}
	if pageSize != "" {
		parsedPageSize, _ = strconv.Atoi(pageSize)
	}

	writeJSON(w, http.StatusOK, dto.PaginatedBookingsResponse{
		Bookings: result.Bookings,
		Pagination: dto.Pagination{
			Page:     parsedPage,
			PageSize: parsedPageSize,
			Total:    result.Total,
		},
	})
}
