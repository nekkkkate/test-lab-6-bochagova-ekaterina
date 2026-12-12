package contract_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/booking"
	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/tests/testutil"
)

func notification() booking.Notification {
	return booking.Notification{UserID: "user1", BookingID: "booking-1", RoomID: "room1", StartAt: testutil.At(10, 0), EndAt: testutil.At(11, 0)}
}

func TestContractNotificationPayload(t *testing.T) {
	requests := make(chan map[string]string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/notifications/bookings" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected request: %s %s, type=%q", r.Method, r.URL.Path, r.Header.Get("Content-Type"))
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode notification: %v", err)
		}
		requests <- payload
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	err := booking.NewHTTPNotifier(server.URL+"/notifications/bookings", server.Client()).SendBookingCreated(context.Background(), notification())
	if err != nil {
		t.Fatal(err)
	}
	payload := <-requests
	want := map[string]string{"user_id": "user1", "booking_id": "booking-1", "room_id": "room1", "start_at": "2030-01-15T10:00:00+03:00", "end_at": "2030-01-15T11:00:00+03:00"}
	if len(payload) != 5 {
		t.Fatalf("payload fields=%v", payload)
	}
	for key, value := range want {
		if payload[key] != value {
			t.Errorf("%s=%q, want %q", key, payload[key], value)
		}
	}
}

func TestContractNotificationTimePrecision(t *testing.T) {
	requests := make(chan map[string]string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode: %v", err)
		}
		requests <- payload
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	n := notification()
	n.StartAt = time.Date(2030, 1, 15, 10, 15, 30, 123456789, time.FixedZone("MSK", 10800))
	n.EndAt = time.Date(2030, 1, 15, 11, 45, 45, 987654321, time.FixedZone("MSK", 10800))
	if err := booking.NewHTTPNotifier(server.URL, server.Client()).SendBookingCreated(context.Background(), n); err != nil {
		t.Fatal(err)
	}
	payload := <-requests
	if payload["start_at"] != "2030-01-15T10:15:30.123456789+03:00" || payload["end_at"] != "2030-01-15T11:45:45.987654321+03:00" {
		t.Fatalf("timestamps=%v", payload)
	}
}

func TestContractNotificationHTTPFailure(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusInternalServerError, http.StatusServiceUnavailable} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
			defer server.Close()
			err := booking.NewHTTPNotifier(server.URL, server.Client()).SendBookingCreated(context.Background(), notification())
			if err == nil || !strings.Contains(err.Error(), strconv.Itoa(status)) {
				t.Fatalf("error=%v, want HTTP status %d", err, status)
			}
		})
	}
}

func TestContractNotificationCancelledContext(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := booking.NewHTTPNotifier(server.URL, server.Client()).SendBookingCreated(ctx, notification())
	if !errors.Is(err, context.Canceled) || calls.Load() != 0 {
		t.Fatalf("err=%v, requests=%d", err, calls.Load())
	}
}
