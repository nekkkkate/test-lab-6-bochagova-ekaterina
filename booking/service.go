package booking

import (
	"context"
	"errors"
	"time"
)

// Repository must check conflicts and cancellation conditions atomically.
type Repository interface {
	Create(context.Context, CreateInput) (Booking, error)
	Get(context.Context, string) (Booking, error)
	List(context.Context, string) ([]Booking, error)
	Cancel(context.Context, string, string, time.Time) (Booking, error)
}

type Notification struct {
	UserID    string    `json:"user_id"`
	BookingID string    `json:"booking_id"`
	RoomID    string    `json:"room_id"`
	StartAt   time.Time `json:"start_at"`
	EndAt     time.Time `json:"end_at"`
}

type NotificationService interface {
	SendBookingCreated(context.Context, Notification) error
}

type Service struct {
	repository Repository
	notifier   NotificationService
	now        func() time.Time
}

func NewService(repository Repository, notifier NotificationService, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{repository: repository, notifier: notifier, now: now}
}

func (s *Service) CreateBooking(ctx context.Context, input CreateInput) (Booking, error) {
	return Booking{}, errors.New("not implemented")
}

func (s *Service) GetBooking(ctx context.Context, id string) (Booking, error) {
	return Booking{}, errors.New("not implemented")
}

func (s *Service) ListBookings(ctx context.Context, roomID string) ([]Booking, error) {
	return nil, errors.New("not implemented")
}

func (s *Service) CancelBooking(ctx context.Context, id, userID string) (Booking, error) {
	return Booking{}, errors.New("not implemented")
}
