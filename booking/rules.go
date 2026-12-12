package booking

import "time"

func ValidateInterval(start, end time.Time) error {
	return nil
}

func Overlaps(startA, endA, startB, endB time.Time) bool {
	return false
}

func ValidateCancellation(b Booking, userID string, now time.Time) error {
	return nil
}
