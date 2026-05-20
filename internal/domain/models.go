package domain

import "time"

type User struct {
	ID        string     `json:"id"`
	Email     string     `json:"email"`
	Role      string     `json:"role"`
	CreatedAt *time.Time `json:"createdAt,omitempty"`
}

type Room struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description *string    `json:"description,omitempty"`
	Capacity    *int       `json:"capacity,omitempty"`
	CreatedAt   *time.Time `json:"createdAt,omitempty"`
}

type Schedule struct {
	ID                 string     `json:"id,omitempty"`
	RoomID             string     `json:"roomId"`
	DaysOfWeek         []int      `json:"daysOfWeek"`
	StartTime          string     `json:"startTime"`
	EndTime            string     `json:"endTime"`
	CreatedAt          *time.Time `json:"createdAt,omitempty"`
	GeneratedUntilDate *time.Time `json:"-"`
}

type Slot struct {
	ID        string    `json:"id"`
	RoomID    string    `json:"roomId"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	CreatedAt time.Time `json:"-"`
}

type Booking struct {
	ID             string     `json:"id"`
	SlotID         string     `json:"slotId"`
	UserID         string     `json:"userId"`
	Status         string     `json:"status"`
	ConferenceLink *string    `json:"conferenceLink,omitempty"`
	CreatedAt      *time.Time `json:"createdAt,omitempty"`
	CancelledAt    *time.Time `json:"-"`
}
