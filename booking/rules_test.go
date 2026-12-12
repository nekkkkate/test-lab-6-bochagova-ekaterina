package booking_test

import (
	"errors"
	"testing"
	"time"

	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/booking"
)

func at(hour, minute int) time.Time {
	return time.Date(2030, 1, 15, hour, minute, 0, 0, time.FixedZone("MSK", 3*60*60))
}

func TestUnitIntervalOrder(t *testing.T) {
	for _, tc := range []struct {
		name       string
		start, end time.Time
		want       error
	}{
		{"forward", at(10, 0), at(11, 0), nil},
		{"equal", at(10, 0), at(10, 0), booking.ErrInvalidInterval},
		{"reverse", at(11, 0), at(10, 0), booking.ErrInvalidInterval},
		{"missing", time.Time{}, time.Time{}, booking.ErrInvalidInterval},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := booking.ValidateInterval(tc.start, tc.end); !errors.Is(err, tc.want) {
				t.Fatalf("ValidateInterval() = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestUnitWorkingHours(t *testing.T) {
	for _, tc := range []struct {
		name       string
		start, end time.Time
		want       error
	}{
		{"opening", at(8, 0), at(8, 30), nil},
		{"closing", at(19, 30), at(20, 0), nil},
		{"before_opening", at(7, 59), at(8, 30), booking.ErrOutsideHours},
		{"after_closing", at(19, 30), at(20, 1), booking.ErrOutsideHours},
		{"after_closing_nanosecond", at(19, 30), at(20, 0).Add(time.Nanosecond), booking.ErrOutsideHours},
		{"overnight", at(19, 30), at(8, 30).AddDate(0, 0, 1), booking.ErrOutsideHours},
		{"different_offsets", at(8, 0).UTC(), at(8, 30).UTC(), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := booking.ValidateInterval(tc.start, tc.end); !errors.Is(err, tc.want) {
				t.Fatalf("ValidateInterval() = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestUnitDuration(t *testing.T) {
	for _, tc := range []struct {
		name     string
		duration time.Duration
		want     error
	}{
		{"29_minutes", 29 * time.Minute, booking.ErrInvalidDuration},
		{"just_below_minimum", 30*time.Minute - time.Nanosecond, booking.ErrInvalidDuration},
		{"30_minutes", 30 * time.Minute, nil},
		{"120_minutes", 120 * time.Minute, nil},
		{"just_above_maximum", 2*time.Hour + time.Nanosecond, booking.ErrInvalidDuration},
		{"121_minutes", 121 * time.Minute, booking.ErrInvalidDuration},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := booking.ValidateInterval(at(10, 0), at(10, 0).Add(tc.duration)); !errors.Is(err, tc.want) {
				t.Fatalf("ValidateInterval() = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestUnitOverlap(t *testing.T) {
	for _, tc := range []struct {
		name       string
		start, end time.Time
		want       bool
	}{
		{"partial", at(10, 30), at(11, 30), true},
		{"equal", at(10, 0), at(11, 0), true},
		{"containing", at(9, 0), at(12, 0), true},
		{"contained", at(10, 15), at(10, 45), true},
		{"touching_left", at(9, 0), at(10, 0), false},
		{"touching_right", at(11, 0), at(12, 0), false},
		{"apart", at(12, 0), at(13, 0), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := booking.Overlaps(at(10, 0), at(11, 0), tc.start, tc.end); got != tc.want {
				t.Fatalf("Overlaps() = %v, want %v", got, tc.want)
			}
			if got := booking.Overlaps(tc.start, tc.end, at(10, 0), at(11, 0)); got != tc.want {
				t.Fatalf("reverse Overlaps() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestUnitCancellation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		user   string
		status booking.Status
		now    time.Time
		want   error
	}{
		{"owner_before_start", "user1", booking.Active, at(10, 0).Add(-time.Nanosecond), nil},
		{"other_user", "user2", booking.Active, at(9, 0), booking.ErrForbidden},
		{"already_cancelled", "user1", booking.Cancelled, at(9, 0), booking.ErrNotActive},
		{"at_start", "user1", booking.Active, at(10, 0), booking.ErrAlreadyStarted},
		{"after_start", "user1", booking.Active, at(10, 0).Add(time.Nanosecond), booking.ErrAlreadyStarted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := booking.Booking{UserID: "user1", StartAt: at(10, 0), EndAt: at(11, 0), Status: tc.status}
			if err := booking.ValidateCancellation(b, tc.user, tc.now); !errors.Is(err, tc.want) {
				t.Fatalf("ValidateCancellation() = %v, want %v", err, tc.want)
			}
		})
	}
}
