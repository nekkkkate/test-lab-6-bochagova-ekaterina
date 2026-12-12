package booking

import (
	"context"
	"log/slog"
	"strings"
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
	if err := ctx.Err(); err != nil {
		return Booking{}, err
	}
	if strings.TrimSpace(input.RoomID) == "" || strings.TrimSpace(input.UserID) == "" {
		return Booking{}, ErrInvalidInput
	}
	if err := ValidateInterval(input.StartAt, input.EndAt); err != nil {
		return Booking{}, err
	}
	b, err := s.repository.Create(ctx, input)
	if err != nil {
		return Booking{}, err
	}
	notification := Notification{UserID: b.UserID, BookingID: b.ID, RoomID: b.RoomID, StartAt: b.StartAt, EndAt: b.EndAt}
	if err := s.notifier.SendBookingCreated(ctx, notification); err != nil {
		slog.WarnContext(ctx, "booking saved, notification failed", "booking_id", b.ID, "error", err)
	}
	return b, nil
}

func (s *Service) GetBooking(ctx context.Context, id string) (Booking, error) {
	return s.repository.Get(ctx, id)
}

func (s *Service) ListBookings(ctx context.Context, roomID string) ([]Booking, error) {
	return s.repository.List(ctx, roomID)
}

func (s *Service) CancelBooking(ctx context.Context, id, userID string) (Booking, error) {
	if strings.TrimSpace(userID) == "" {
		return Booking{}, ErrInvalidInput
	}
	return s.repository.Cancel(ctx, id, userID, s.now())
}
