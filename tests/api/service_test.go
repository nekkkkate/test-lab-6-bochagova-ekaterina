package api_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/booking"
	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/tests/testutil"
)

func TestAPICreateBooking(t *testing.T) {
	input := testutil.Input()
	var events []string
	repo := testutil.RepositoryStub{CreateFunc: func(_ context.Context, got booking.CreateInput) (booking.Booking, error) {
		if got != input {
			t.Fatalf("saved input = %+v, want %+v", got, input)
		}
		events = append(events, "save")
		return testutil.Saved(got, "booking-1"), nil
	}}
	notifier := testutil.NotifyFunc(func(_ context.Context, n booking.Notification) error {
		events = append(events, "notify")
		want := booking.Notification{UserID: "user1", BookingID: "booking-1", RoomID: "room1", StartAt: testutil.At(10, 0), EndAt: testutil.At(11, 0)}
		if n.UserID != want.UserID || n.BookingID != want.BookingID || n.RoomID != want.RoomID || !n.StartAt.Equal(want.StartAt) || !n.EndAt.Equal(want.EndAt) {
			t.Fatalf("notification = %+v, want %+v", n, want)
		}
		return nil
	})
	svc := booking.NewService(repo, notifier, nil)
	got, err := svc.CreateBooking(context.Background(), input)
	if err != nil || got != testutil.Saved(input, "booking-1") {
		t.Fatalf("CreateBooking() = %+v, %v", got, err)
	}
	if !reflect.DeepEqual(events, []string{"save", "notify"}) {
		t.Fatalf("events = %v, want [save notify]", events)
	}
}

func TestAPIInvalidInputHasNoSideEffects(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*booking.CreateInput)
		want   error
	}{
		{"no_room", func(i *booking.CreateInput) { i.RoomID = "" }, booking.ErrInvalidInput},
		{"no_user", func(i *booking.CreateInput) { i.UserID = "  " }, booking.ErrInvalidInput},
		{"reverse", func(i *booking.CreateInput) { i.EndAt = i.StartAt.Add(-time.Hour) }, booking.ErrInvalidInterval},
		{"too_short", func(i *booking.CreateInput) { i.EndAt = i.StartAt.Add(29 * time.Minute) }, booking.ErrInvalidDuration},
		{"outside_hours", func(i *booking.CreateInput) { i.StartAt = testutil.At(7, 0) }, booking.ErrOutsideHours},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			repo := testutil.RepositoryStub{CreateFunc: func(context.Context, booking.CreateInput) (booking.Booking, error) {
				calls++
				return booking.Booking{}, nil
			}}
			notify := testutil.NotifyFunc(func(context.Context, booking.Notification) error { calls++; return nil })
			input := testutil.Input()
			tc.change(&input)
			got, err := booking.NewService(repo, notify, nil).CreateBooking(context.Background(), input)
			if !errors.Is(err, tc.want) || got.ID != "" || calls != 0 {
				t.Fatalf("got = %+v, err = %v, side effects = %d", got, err, calls)
			}
		})
	}
}

func TestAPIRepositoryFailureDoesNotNotify(t *testing.T) {
	for _, want := range []error{booking.ErrConflict, booking.ErrRoomNotFound, errors.New("disk full")} {
		t.Run(want.Error(), func(t *testing.T) {
			repo := testutil.RepositoryStub{CreateFunc: func(context.Context, booking.CreateInput) (booking.Booking, error) {
				return booking.Booking{}, want
			}}
			calls := 0
			notify := testutil.NotifyFunc(func(context.Context, booking.Notification) error { calls++; return nil })
			got, err := booking.NewService(repo, notify, nil).CreateBooking(context.Background(), testutil.Input())
			if !errors.Is(err, want) || got.ID != "" || calls != 0 {
				t.Fatalf("got = %+v, err = %v, notifications = %d", got, err, calls)
			}
		})
	}
}

func TestAPICancelUsesCallerAndClock(t *testing.T) {
	want := testutil.Saved(testutil.Input(), "booking-1")
	want.Status = booking.Cancelled
	calls := 0
	repo := testutil.RepositoryStub{CancelFunc: func(_ context.Context, id, userID string, now time.Time) (booking.Booking, error) {
		calls++
		if id != "booking-1" || userID != "user1" || !now.Equal(testutil.At(9, 59)) {
			t.Fatalf("Cancel arguments: %q, %q, %v", id, userID, now)
		}
		return want, nil
	}}
	notify := testutil.NotifyFunc(func(context.Context, booking.Notification) error { t.Fatal("unexpected notification"); return nil })
	svc := booking.NewService(repo, notify, func() time.Time { return testutil.At(9, 59) })
	got, err := svc.CancelBooking(context.Background(), "booking-1", "user1")
	if err != nil || got != want || calls != 1 {
		t.Fatalf("CancelBooking() = %+v, %v; calls = %d", got, err, calls)
	}
}

func TestAPINotificationFailureKeepsBooking(t *testing.T) {
	saved := false
	repo := testutil.RepositoryStub{CreateFunc: func(_ context.Context, input booking.CreateInput) (booking.Booking, error) {
		saved = true
		return testutil.Saved(input, "booking-1"), nil
	}}
	notify := testutil.NotifyFunc(func(context.Context, booking.Notification) error { return errors.New("notification unavailable") })
	got, err := booking.NewService(repo, notify, nil).CreateBooking(context.Background(), testutil.Input())
	if err != nil || got.ID != "booking-1" || got.Status != booking.Active || !saved {
		t.Fatalf("CreateBooking() = %+v, %v, persisted = %v", got, err, saved)
	}
}

func TestAPIGetAndListPreserveStatuses(t *testing.T) {
	active := testutil.Saved(testutil.Input(), "booking-2")
	cancelled := testutil.Saved(testutil.Input(), "booking-1")
	cancelled.Status = booking.Cancelled
	repo := testutil.RepositoryStub{
		GetFunc: func(_ context.Context, id string) (booking.Booking, error) {
			if id != "booking-1" {
				t.Fatalf("Get id = %q", id)
			}
			return cancelled, nil
		},
		ListFunc: func(_ context.Context, roomID string) ([]booking.Booking, error) {
			if roomID != "room1" {
				t.Fatalf("List room = %q", roomID)
			}
			return []booking.Booking{cancelled, active}, nil
		},
	}
	svc := booking.NewService(repo, nil, nil)
	got, err := svc.GetBooking(context.Background(), "booking-1")
	if err != nil || got != cancelled {
		t.Fatalf("GetBooking() = %+v, %v", got, err)
	}
	list, err := svc.ListBookings(context.Background(), "room1")
	if err != nil || !reflect.DeepEqual(list, []booking.Booking{cancelled, active}) {
		t.Fatalf("ListBookings() = %+v, %v", list, err)
	}
}

func TestAPICancelledContextHasNoSideEffects(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	svc := booking.NewService(testutil.RepositoryStub{}, nil, nil)
	_, err := svc.CreateBooking(ctx, testutil.Input())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
