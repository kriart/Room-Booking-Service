package dto

import "room-booking-service/internal/domain"

type CreateScheduleRequest struct {
	ID         string `json:"id,omitempty"`
	RoomID     string `json:"roomId"`
	DaysOfWeek []int  `json:"daysOfWeek"`
	StartTime  string `json:"startTime"`
	EndTime    string `json:"endTime"`
}

type ScheduleResponse struct {
	Schedule domain.Schedule `json:"schedule"`
}
