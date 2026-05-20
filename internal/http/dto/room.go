package dto

import "room-booking-service/internal/domain"

type CreateRoomRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Capacity    *int    `json:"capacity"`
}

type RoomsResponse struct {
	Rooms []domain.Room `json:"rooms"`
}

type RoomResponse struct {
	Room domain.Room `json:"room"`
}
