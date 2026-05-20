package dto

import "room-booking-service/internal/domain"

type CreateBookingRequest struct {
	SlotID               string `json:"slotId"`
	CreateConferenceLink bool   `json:"createConferenceLink"`
}

type BookingResponse struct {
	Booking domain.Booking `json:"booking"`
}

type BookingsResponse struct {
	Bookings []domain.Booking `json:"bookings"`
}

type PaginatedBookingsResponse struct {
	Bookings   []domain.Booking `json:"bookings"`
	Pagination Pagination       `json:"pagination"`
}

type Pagination struct {
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
	Total    int `json:"total"`
}
