package testutil

import (
	"context"
	"errors"
	"time"

	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/booking"
)

type RepositoryStub struct {
	CreateFunc func(context.Context, booking.CreateInput) (booking.Booking, error)
	GetFunc    func(context.Context, string) (booking.Booking, error)
	ListFunc   func(context.Context, string) ([]booking.Booking, error)
	CancelFunc func(context.Context, string, string, time.Time) (booking.Booking, error)
}

func (s RepositoryStub) Create(ctx context.Context, input booking.CreateInput) (booking.Booking, error) {
	if s.CreateFunc == nil {
		return booking.Booking{}, errors.New("unexpected Create call")
	}
	return s.CreateFunc(ctx, input)
}

func (s RepositoryStub) Get(ctx context.Context, id string) (booking.Booking, error) {
	if s.GetFunc == nil {
		return booking.Booking{}, errors.New("unexpected Get call")
	}
	return s.GetFunc(ctx, id)
}

func (s RepositoryStub) List(ctx context.Context, roomID string) ([]booking.Booking, error) {
	if s.ListFunc == nil {
		return nil, errors.New("unexpected List call")
	}
	return s.ListFunc(ctx, roomID)
}

func (s RepositoryStub) Cancel(ctx context.Context, id, userID string, now time.Time) (booking.Booking, error) {
	if s.CancelFunc == nil {
		return booking.Booking{}, errors.New("unexpected Cancel call")
	}
	return s.CancelFunc(ctx, id, userID, now)
}

type NotifyFunc func(context.Context, booking.Notification) error

func (f NotifyFunc) SendBookingCreated(ctx context.Context, n booking.Notification) error {
	return f(ctx, n)
}

func At(hour, minute int) time.Time {
	return time.Date(2030, 1, 15, hour, minute, 0, 0, time.FixedZone("MSK", 3*60*60))
}

func Input() booking.CreateInput {
	return booking.CreateInput{RoomID: "room1", UserID: "user1", StartAt: At(10, 0), EndAt: At(11, 0)}
}

func Saved(input booking.CreateInput, id string) booking.Booking {
	return booking.Booking{ID: id, RoomID: input.RoomID, UserID: input.UserID, StartAt: input.StartAt, EndAt: input.EndAt, Status: booking.Active}
}
