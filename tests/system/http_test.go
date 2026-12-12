package system_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/booking"
	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/httpapi"
	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/tests/testutil"
)

const requestJSON = `{"room_id":"room1","user_id":"user1","start_at":"2030-01-15T10:00:00+03:00","end_at":"2030-01-15T11:00:00+03:00"}`

func request(t *testing.T, client *http.Client, method, url, body string) (int, []byte) {
	t.Helper()
	r, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	response, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, data
}

func TestSystemHTTPFlow(t *testing.T) {
	var calls atomic.Int32
	notifications := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var n booking.Notification
		if err := json.NewDecoder(r.Body).Decode(&n); err != nil {
			t.Errorf("notification JSON: %v", err)
		}
		if n.UserID == "" || n.BookingID == "" || n.RoomID != "room1" || !n.StartAt.Equal(testutil.At(10, 0)) || !n.EndAt.Equal(testutil.At(11, 0)) {
			t.Errorf("notification=%+v", n)
		}
		calls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer notifications.Close()
	path := filepath.Join(t.TempDir(), "bookings.json")
	svc := booking.NewService(open(t, path), booking.NewHTTPNotifier(notifications.URL, notifications.Client()), func() time.Time { return testutil.At(9, 0) })
	server := httptest.NewServer(httpapi.NewHandler(svc))
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	status, data := request(t, client, http.MethodPost, server.URL+"/bookings", requestJSON)
	var first booking.Booking
	if err := json.Unmarshal(data, &first); err != nil {
		t.Fatal(err)
	}
	if status != 201 || first.ID == "" || first.Status != booking.Active {
		t.Fatalf("create status=%d body=%s", status, data)
	}
	status, _ = request(t, client, http.MethodPost, server.URL+"/bookings", requestJSON)
	if status != 409 {
		t.Fatalf("conflict status=%d", status)
	}
	status, _ = request(t, client, http.MethodPost, server.URL+"/bookings/"+first.ID+"/cancel", `{"user_id":"user2"}`)
	if status != 403 {
		t.Fatalf("foreign cancel status=%d", status)
	}
	status, _ = request(t, client, http.MethodPost, server.URL+"/bookings/"+first.ID+"/cancel", `{"user_id":"user1"}`)
	if status != 200 {
		t.Fatalf("cancel status=%d", status)
	}
	status, _ = request(t, client, http.MethodPost, server.URL+"/bookings/"+first.ID+"/cancel", `{"user_id":"user1"}`)
	if status != 409 {
		t.Fatalf("repeated cancel status=%d", status)
	}
	status, data = request(t, client, http.MethodPost, server.URL+"/bookings", strings.Replace(requestJSON, "user1", "user2", 1))
	var second booking.Booking
	if err := json.Unmarshal(data, &second); err != nil {
		t.Fatal(err)
	}
	if status != 201 || second.ID == first.ID || second.Status != booking.Active {
		t.Fatalf("rebook status=%d body=%s", status, data)
	}
	status, data = request(t, client, http.MethodGet, server.URL+"/rooms/room1/bookings", "")
	var list []booking.Booking
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if status != 200 || len(list) != 2 || calls.Load() != 2 {
		t.Fatalf("list status=%d bookings=%+v notifications=%d", status, list, calls.Load())
	}
	server.Close()
	reopened := booking.NewService(open(t, path), &recorder{}, nil)
	stored, err := reopened.GetBooking(context.Background(), first.ID)
	if err != nil || stored.Status != booking.Cancelled {
		t.Fatalf("reopened=%+v, %v", stored, err)
	}
}

func TestSystemHTTPNotificationFailureKeepsBooking(t *testing.T) {
	var calls atomic.Int32
	notifications := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer notifications.Close()
	svc := booking.NewService(open(t, filepath.Join(t.TempDir(), "bookings.json")), booking.NewHTTPNotifier(notifications.URL, notifications.Client()), nil)
	server := httptest.NewServer(httpapi.NewHandler(svc))
	defer server.Close()
	status, data := request(t, server.Client(), http.MethodPost, server.URL+"/bookings", requestJSON)
	var created booking.Booking
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if status != 201 || created.ID == "" || calls.Load() != 1 {
		t.Fatalf("status=%d body=%s notifications=%d", status, data, calls.Load())
	}
	status, data = request(t, server.Client(), http.MethodGet, server.URL+"/bookings/"+created.ID, "")
	var stored booking.Booking
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatal(err)
	}
	if status != 200 || stored.Status != booking.Active || stored.ID != created.ID {
		t.Fatalf("status=%d body=%s", status, data)
	}
}
