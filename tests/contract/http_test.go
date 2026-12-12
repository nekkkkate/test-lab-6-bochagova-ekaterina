package contract_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/booking"
	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/httpapi"
	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/tests/testutil"
)

const validJSON = `{"room_id":"room1","user_id":"user1","start_at":"2030-01-15T10:00:00+03:00","end_at":"2030-01-15T11:00:00+03:00"}`

func handler(repo testutil.RepositoryStub) http.Handler {
	return httpapi.NewHandler(booking.NewService(repo, testutil.NotifyFunc(func(context.Context, booking.Notification) error { return nil }), func() time.Time { return testutil.At(9, 0) }))
}

func TestContractBookingJSON(t *testing.T) {
	repo := testutil.RepositoryStub{CreateFunc: func(_ context.Context, input booking.CreateInput) (booking.Booking, error) {
		return testutil.Saved(input, "booking-1"), nil
	}}
	w := httptest.NewRecorder()
	handler(repo).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/bookings", strings.NewReader(validJSON)))
	if w.Code != http.StatusCreated || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("status=%d type=%q body=%s", w.Code, w.Header().Get("Content-Type"), w.Body)
	}
	var got map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"id": "booking-1", "room_id": "room1", "user_id": "user1", "start_at": "2030-01-15T10:00:00+03:00", "end_at": "2030-01-15T11:00:00+03:00", "status": "ACTIVE"}
	if len(got) != 6 {
		t.Fatalf("response fields=%v", got)
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s=%q, want %q", key, got[key], value)
		}
	}
}

func TestContractEmptyListJSON(t *testing.T) {
	repo := testutil.RepositoryStub{ListFunc: func(context.Context, string) ([]booking.Booking, error) { return []booking.Booking{}, nil }}
	w := httptest.NewRecorder()
	handler(repo).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/rooms/room1/bookings", nil))
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
}

func TestContractErrorJSON(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"conflict", booking.ErrConflict, 409, "BOOKING_CONFLICT"},
		{"missing", booking.ErrBookingNotFound, 404, "BOOKING_NOT_FOUND"},
		{"room", booking.ErrRoomNotFound, 404, "ROOM_NOT_FOUND"},
		{"forbidden", booking.ErrForbidden, 403, "FORBIDDEN"},
		{"duration", booking.ErrInvalidDuration, 400, "INVALID_DURATION"},
		{"interval", booking.ErrInvalidInterval, 400, "INVALID_INTERVAL"},
		{"hours", booking.ErrOutsideHours, 400, "OUTSIDE_WORKING_HOURS"},
		{"cancelled", booking.ErrNotActive, 409, "NOT_ACTIVE"},
		{"started", booking.ErrAlreadyStarted, 409, "ALREADY_STARTED"},
		{"internal", errors.New("secret database path"), 500, "INTERNAL_ERROR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.RepositoryStub{GetFunc: func(context.Context, string) (booking.Booking, error) { return booking.Booking{}, tc.err }}
			w := httptest.NewRecorder()
			handler(repo).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bookings/booking-1", nil))
			var got struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("invalid JSON: %v body=%s", err, w.Body)
			}
			if w.Code != tc.status || got.Code != tc.code || got.Message == "" || strings.Contains(w.Body.String(), "secret") {
				t.Fatalf("status=%d body=%s", w.Code, w.Body)
			}
		})
	}
}

func TestContractStrictRequestJSON(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"broken", `{"room_id":`},
		{"null", `null`},
		{"empty", `{}`},
		{"unknown_field", strings.Replace(validJSON, `"room_id"`, `"unknown"`, 1)},
		{"trailing_document", validJSON + ` {}`},
		{"wrong_type", strings.Replace(validJSON, `"user1"`, `123`, 1)},
		{"missing_offset", strings.Replace(validJSON, `10:00:00+03:00`, `10:00:00`, 1)},
		{"too_large", strings.Replace(validJSON, `user1`, strings.Repeat("u", 1024*1024+1), 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			repo := testutil.RepositoryStub{CreateFunc: func(_ context.Context, input booking.CreateInput) (booking.Booking, error) {
				calls++
				return testutil.Saved(input, "booking-1"), nil
			}}
			w := httptest.NewRecorder()
			handler(repo).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/bookings", strings.NewReader(tc.body)))
			if w.Code != http.StatusBadRequest || calls != 0 {
				t.Fatalf("status=%d saves=%d body=%s", w.Code, calls, w.Body)
			}
		})
	}
}

func TestContractCancelJSON(t *testing.T) {
	called := false
	repo := testutil.RepositoryStub{CancelFunc: func(_ context.Context, id, user string, now time.Time) (booking.Booking, error) {
		called = true
		if id != "booking-1" || user != "user1" || !now.Equal(testutil.At(9, 0)) {
			t.Fatalf("cancel arguments: %q, %q, %v", id, user, now)
		}
		b := testutil.Saved(testutil.Input(), id)
		b.Status = booking.Cancelled
		return b, nil
	}}
	w := httptest.NewRecorder()
	handler(repo).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/bookings/booking-1/cancel", strings.NewReader(`{"user_id":"user1"}`)))
	var got booking.Booking
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || got.ID != "booking-1" || got.Status != booking.Cancelled || !called {
		t.Fatalf("status=%d booking=%+v called=%v", w.Code, got, called)
	}
}
