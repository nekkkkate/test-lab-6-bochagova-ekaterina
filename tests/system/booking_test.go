package system_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/booking"
	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/tests/testutil"
)

type recorder struct {
	mu    sync.Mutex
	items []booking.Notification
}

func (r *recorder) SendBookingCreated(_ context.Context, n booking.Notification) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items = append(r.items, n)
	return nil
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.items)
}

func open(t *testing.T, path string) *booking.FileRepository {
	t.Helper()
	r, err := booking.NewFileRepository(path, []booking.Room{{ID: "room1", Name: "Первая"}, {ID: "room2", Name: "Вторая"}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func system(t *testing.T) (*booking.Service, *recorder, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bookings.json")
	r := open(t, path)
	n := &recorder{}
	return booking.NewService(r, n, func() time.Time { return testutil.At(9, 0) }), n, path
}

func create(t *testing.T, svc *booking.Service, input booking.CreateInput) booking.Booking {
	t.Helper()
	b, err := svc.CreateBooking(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSystemCancelAndRebook(t *testing.T) {
	svc, notifications, _ := system(t)
	old := create(t, svc, testutil.Input())
	cancelled, err := svc.CancelBooking(context.Background(), old.ID, "user1")
	if err != nil || cancelled.Status != booking.Cancelled {
		t.Fatalf("cancel = %+v, %v", cancelled, err)
	}
	if _, err := svc.CancelBooking(context.Background(), old.ID, "user1"); !errors.Is(err, booking.ErrNotActive) {
		t.Fatalf("repeated cancellation = %v", err)
	}
	input := testutil.Input()
	input.UserID = "user2"
	newBooking := create(t, svc, input)
	stored, err := svc.GetBooking(context.Background(), old.ID)
	if err != nil || stored.Status != booking.Cancelled || newBooking.Status != booking.Active || old.ID == newBooking.ID || notifications.count() != 2 {
		t.Fatalf("old=%+v, new=%+v, err=%v, notifications=%d", stored, newBooking, err, notifications.count())
	}
}

func TestSystemConflictAndNeighbours(t *testing.T) {
	svc, notifications, _ := system(t)
	create(t, svc, testutil.Input())
	input := testutil.Input()
	input.StartAt, input.EndAt = testutil.At(10, 30), testutil.At(11, 30)
	if _, err := svc.CreateBooking(context.Background(), input); !errors.Is(err, booking.ErrConflict) {
		t.Fatalf("conflict = %v", err)
	}
	input.StartAt, input.EndAt = testutil.At(11, 0), testutil.At(12, 0)
	create(t, svc, input)
	input.RoomID, input.StartAt, input.EndAt = "room2", testutil.At(10, 30), testutil.At(11, 30)
	create(t, svc, input)
	room1, err := svc.ListBookings(context.Background(), "room1")
	if err != nil || len(room1) != 2 || notifications.count() != 3 {
		t.Fatalf("room1=%+v, err=%v, notifications=%d", room1, err, notifications.count())
	}
}

func TestSystemForbiddenCancellation(t *testing.T) {
	for _, tc := range []struct {
		name, user string
		now        time.Time
		want       error
	}{
		{"other_owner", "user2", testutil.At(9, 0), booking.ErrForbidden},
		{"exact_start", "user1", testutil.At(10, 0), booking.ErrAlreadyStarted},
		{"after_start", "user1", testutil.At(10, 1), booking.ErrAlreadyStarted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bookings.json")
			n := &recorder{}
			svc := booking.NewService(open(t, path), n, func() time.Time { return tc.now })
			b := create(t, svc, testutil.Input())
			if _, err := svc.CancelBooking(context.Background(), b.ID, tc.user); !errors.Is(err, tc.want) {
				t.Fatalf("cancel = %v, want %v", err, tc.want)
			}
			stored, err := svc.GetBooking(context.Background(), b.ID)
			if err != nil || stored.Status != booking.Active || n.count() != 1 {
				t.Fatalf("stored=%+v, err=%v, notifications=%d", stored, err, n.count())
			}
		})
	}
}

func TestSystemValidationDoesNotPersist(t *testing.T) {
	svc, n, _ := system(t)
	input := testutil.Input()
	input.StartAt, input.EndAt = testutil.At(8, 0), testutil.At(8, 30)
	create(t, svc, input)
	for _, tc := range []struct {
		start, end time.Time
		want       error
	}{
		{testutil.At(12, 0), testutil.At(12, 29), booking.ErrInvalidDuration},
		{testutil.At(19, 30), testutil.At(20, 1), booking.ErrOutsideHours},
		{testutil.At(10, 0), testutil.At(10, 0), booking.ErrInvalidInterval},
	} {
		input.StartAt, input.EndAt = tc.start, tc.end
		if _, err := svc.CreateBooking(context.Background(), input); !errors.Is(err, tc.want) {
			t.Fatalf("create = %v, want %v", err, tc.want)
		}
	}
	list, err := svc.ListBookings(context.Background(), "room1")
	if err != nil || len(list) != 1 || n.count() != 1 {
		t.Fatalf("bookings=%+v, err=%v, notifications=%d", list, err, n.count())
	}
}

func TestSystemReopenPreservesRoomsStatusesAndIDs(t *testing.T) {
	svc, n, path := system(t)
	first := create(t, svc, testutil.Input())
	if _, err := svc.CancelBooking(context.Background(), first.ID, "user1"); err != nil {
		t.Fatal(err)
	}
	input := testutil.Input()
	input.RoomID = "room2"
	second := create(t, svc, input)
	reopened := booking.NewService(open(t, path), n, func() time.Time { return testutil.At(9, 0) })
	got, err := reopened.GetBooking(context.Background(), first.ID)
	if err != nil || got.Status != booking.Cancelled {
		t.Fatalf("reopened cancelled = %+v, %v", got, err)
	}
	for room, id := range map[string]string{"room1": first.ID, "room2": second.ID} {
		list, err := reopened.ListBookings(context.Background(), room)
		if err != nil || len(list) != 1 || list[0].ID != id || list[0].RoomID != room {
			t.Fatalf("%s list = %+v, %v", room, list, err)
		}
	}
	third := create(t, reopened, testutil.Input())
	if third.ID == first.ID || third.ID == second.ID {
		t.Fatalf("reused ID %q", third.ID)
	}
}

func TestSystemConcurrentCreate(t *testing.T) {
	svc, n, _ := system(t)
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, user := range []string{"user1", "user2"} {
		go func(user string) {
			<-start
			input := testutil.Input()
			input.UserID = user
			_, err := svc.CreateBooking(context.Background(), input)
			results <- err
		}(user)
	}
	close(start)
	success, conflict := 0, 0
	for i := 0; i < 2; i++ {
		err := <-results
		switch {
		case err == nil:
			success++
		case errors.Is(err, booking.ErrConflict):
			conflict++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	list, err := svc.ListBookings(context.Background(), "room1")
	if err != nil || success != 1 || conflict != 1 || len(list) != 1 || n.count() != 1 {
		t.Fatalf("success=%d conflict=%d bookings=%+v err=%v notifications=%d", success, conflict, list, err, n.count())
	}
}

func TestSystemConcurrentCancel(t *testing.T) {
	svc, n, _ := system(t)
	b := create(t, svc, testutil.Input())
	start := make(chan struct{})
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { <-start; _, err := svc.CancelBooking(context.Background(), b.ID, "user1"); results <- err }()
	}
	close(start)
	success, rejected := 0, 0
	for i := 0; i < 2; i++ {
		err := <-results
		switch {
		case err == nil:
			success++
		case errors.Is(err, booking.ErrNotActive):
			rejected++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	stored, err := svc.GetBooking(context.Background(), b.ID)
	if err != nil || success != 1 || rejected != 1 || stored.Status != booking.Cancelled || n.count() != 1 {
		t.Fatalf("success=%d rejected=%d stored=%+v err=%v notifications=%d", success, rejected, stored, err, n.count())
	}
}

func TestSystemFailedWriteDoesNotChangeState(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "db")
	path := filepath.Join(dir, "bookings.json")
	n := &recorder{}
	svc := booking.NewService(open(t, path), n, func() time.Time { return testutil.At(9, 0) })
	b := create(t, svc, testutil.Input())
	if err := os.Rename(dir, dir+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("blocks directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CancelBooking(context.Background(), b.ID, "user1"); err == nil {
		t.Fatal("expected failed write")
	}
	input := testutil.Input()
	input.StartAt, input.EndAt = testutil.At(12, 0), testutil.At(13, 0)
	if _, err := svc.CreateBooking(context.Background(), input); err == nil {
		t.Fatal("expected failed write")
	}
	stored, err := svc.GetBooking(context.Background(), b.ID)
	list, listErr := svc.ListBookings(context.Background(), "room1")
	if err != nil || listErr != nil || stored.Status != booking.Active || len(list) != 1 || n.count() != 1 {
		t.Fatalf("stored=%+v list=%+v err=%v/%v notifications=%d", stored, list, err, listErr, n.count())
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir+"-old", dir); err != nil {
		t.Fatal(err)
	}
	reopened := booking.NewService(open(t, path), n, nil)
	stored, err = reopened.GetBooking(context.Background(), b.ID)
	if err != nil || stored.Status != booking.Active {
		t.Fatalf("persisted booking = %+v, %v", stored, err)
	}
}

func TestSystemCorruptFileRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bookings.json")
	if err := os.WriteFile(path, []byte("{broken json"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := booking.NewFileRepository(path, nil); err == nil {
		t.Fatal("corrupt data must not be overwritten")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "{broken json" {
		t.Fatalf("source data changed: %q, %v", data, err)
	}
}

func TestSystemMissingEntitiesAndEmptyList(t *testing.T) {
	svc, n, _ := system(t)
	list, err := svc.ListBookings(context.Background(), "room1")
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("empty room list = %+v, %v", list, err)
	}
	if _, err := svc.GetBooking(context.Background(), "unknown"); !errors.Is(err, booking.ErrBookingNotFound) {
		t.Fatalf("get = %v", err)
	}
	if _, err := svc.CancelBooking(context.Background(), "unknown", "user1"); !errors.Is(err, booking.ErrBookingNotFound) {
		t.Fatalf("cancel = %v", err)
	}
	if _, err := svc.ListBookings(context.Background(), "unknown"); !errors.Is(err, booking.ErrRoomNotFound) {
		t.Fatalf("list = %v", err)
	}
	input := testutil.Input()
	input.RoomID = "unknown"
	if _, err := svc.CreateBooking(context.Background(), input); !errors.Is(err, booking.ErrRoomNotFound) {
		t.Fatalf("create = %v", err)
	}
	if n.count() != 0 {
		t.Fatal("unexpected notifications")
	}
}

func TestSystemCancelledContextDoesNotModifyStorage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bookings.json")
	repo := open(t, path)
	svc := booking.NewService(repo, &recorder{}, func() time.Time { return testutil.At(9, 0) })
	b := create(t, svc, testutil.Input())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := repo.Create(ctx, testutil.Input()); !errors.Is(err, context.Canceled) {
		t.Fatalf("create=%v", err)
	}
	if _, err := repo.Cancel(ctx, b.ID, "user1", testutil.At(9, 0)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel=%v", err)
	}
	if _, err := repo.Get(ctx, b.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("get=%v", err)
	}
	if _, err := repo.List(ctx, "room1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("list=%v", err)
	}
	got, err := repo.Get(context.Background(), b.ID)
	if err != nil || got.Status != booking.Active {
		t.Fatalf("stored=%+v, %v", got, err)
	}
}

func TestSystemRestoredCounterDoesNotOverwriteBooking(t *testing.T) {
	svc, n, path := system(t)
	old := create(t, svc, testutil.Input())
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot map[string]json.RawMessage
	if err := json.Unmarshal(contents, &snapshot); err != nil {
		t.Fatal(err)
	}
	delete(snapshot, "next_id")
	contents, err = json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, contents, 0600); err != nil {
		t.Fatal(err)
	}
	reopened := booking.NewService(open(t, path), n, nil)
	input := testutil.Input()
	input.UserID = "user2"
	input.StartAt, input.EndAt = testutil.At(12, 0), testutil.At(13, 0)
	newBooking := create(t, reopened, input)
	stored, err := reopened.GetBooking(context.Background(), old.ID)
	list, listErr := reopened.ListBookings(context.Background(), "room1")
	if err != nil || listErr != nil || newBooking.ID == old.ID || stored.UserID != "user1" || len(list) != 2 {
		t.Fatalf("old=%+v new=%+v list=%+v errors=%v/%v", stored, newBooking, list, err, listErr)
	}
}
