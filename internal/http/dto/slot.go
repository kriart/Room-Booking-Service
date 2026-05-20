package dto

import "room-booking-service/internal/domain"

type SlotsResponse struct {
	Slots []domain.Slot `json:"slots"`
}
