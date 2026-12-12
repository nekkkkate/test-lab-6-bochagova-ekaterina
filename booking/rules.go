package booking

import "time"

func ValidateInterval(start, end time.Time) error {
	if start.IsZero() || end.IsZero() || !start.Before(end) {
		return ErrInvalidInterval
	}
	location := time.FixedZone("MSK", 3*60*60)
	localStart, localEnd := start.In(location), end.In(location)
	year, month, day := localStart.Date()
	opening := time.Date(year, month, day, 8, 0, 0, 0, location)
	closing := time.Date(year, month, day, 20, 0, 0, 0, location)
	if localStart.Before(opening) || localEnd.After(closing) {
		return ErrOutsideHours
	}
	if duration := end.Sub(start); duration < 30*time.Minute || duration > 2*time.Hour {
		return ErrInvalidDuration
	}
	return nil
}

func Overlaps(startA, endA, startB, endB time.Time) bool {
	return startA.Before(endB) && startB.Before(endA)
}

func ValidateCancellation(b Booking, userID string, now time.Time) error {
	if b.UserID != userID {
		return ErrForbidden
	}
	if b.Status != Active {
		return ErrNotActive
	}
	if !now.Before(b.StartAt) {
		return ErrAlreadyStarted
	}
	return nil
}
