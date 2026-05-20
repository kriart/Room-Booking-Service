package domain

import "fmt"

type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func NewAPIError(status int, code, message string) *APIError {
	return &APIError{Status: status, Code: code, Message: message}
}

var (
	ErrInvalidRequest    = NewAPIError(400, "INVALID_REQUEST", "invalid request")
	ErrUnauthorized      = NewAPIError(401, "UNAUTHORIZED", "unauthorized")
	ErrForbidden         = NewAPIError(403, "FORBIDDEN", "forbidden")
	ErrRoomNotFound      = NewAPIError(404, "ROOM_NOT_FOUND", "room not found")
	ErrSlotNotFound      = NewAPIError(404, "SLOT_NOT_FOUND", "slot not found")
	ErrBookingNotFound   = NewAPIError(404, "BOOKING_NOT_FOUND", "booking not found")
	ErrScheduleExists    = NewAPIError(409, "SCHEDULE_EXISTS", "schedule for this room already exists and cannot be changed")
	ErrSlotAlreadyBooked = NewAPIError(409, "SLOT_ALREADY_BOOKED", "slot is already booked")
)
