package booking

import (
	"errors"
	"time"
)

type Status string

const (
	Active    Status = "ACTIVE"
	Cancelled Status = "CANCELLED"
)

var (
	ErrInvalidInput    = errors.New("room_id and user_id must be non-empty")
	ErrInvalidInterval = errors.New("start must be before end")
	ErrOutsideHours    = errors.New("booking must be within one working day, 08:00-20:00 MSK")
	ErrInvalidDuration = errors.New("duration must be between 30 minutes and 2 hours")
	ErrRoomNotFound    = errors.New("room not found")
	ErrBookingNotFound = errors.New("booking not found")
	ErrConflict        = errors.New("room is already booked for this interval")
	ErrForbidden       = errors.New("only the owner can cancel a booking")
	ErrNotActive       = errors.New("booking is not active")
	ErrAlreadyStarted  = errors.New("booking has already started")
)

type Room struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Booking struct {
	ID      string    `json:"id"`
	RoomID  string    `json:"room_id"`
	UserID  string    `json:"user_id"`
	StartAt time.Time `json:"start_at"`
	EndAt   time.Time `json:"end_at"`
	Status  Status    `json:"status"`
}

type CreateInput struct {
	RoomID  string    `json:"room_id"`
	UserID  string    `json:"user_id"`
	StartAt time.Time `json:"start_at"`
	EndAt   time.Time `json:"end_at"`
}
