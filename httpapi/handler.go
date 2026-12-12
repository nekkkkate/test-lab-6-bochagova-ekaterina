package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/booking"
)

func NewHandler(service *booking.Service) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /bookings", func(w http.ResponseWriter, r *http.Request) {
		var input booking.CreateInput
		if !readJSON(w, r, &input) {
			return
		}
		b, err := service.CreateBooking(r.Context(), input)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, b)
	})
	mux.HandleFunc("GET /bookings/{id}", func(w http.ResponseWriter, r *http.Request) {
		b, err := service.GetBooking(r.Context(), r.PathValue("id"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, b)
	})
	mux.HandleFunc("GET /rooms/{id}/bookings", func(w http.ResponseWriter, r *http.Request) {
		list, err := service.ListBookings(r.Context(), r.PathValue("id"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	})
	mux.HandleFunc("POST /bookings/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			UserID string `json:"user_id"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		b, err := service.CancelBooking(r.Context(), r.PathValue("id"), input.UserID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, b)
	})
	return mux
}

type errorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func readJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	var extra any
	if err := decoder.Decode(destination); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Code: "INVALID_JSON", Message: "invalid JSON request"})
		return false
	}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Code: "INVALID_JSON", Message: "request must contain exactly one JSON object"})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, err error) {
	status, code := http.StatusInternalServerError, "INTERNAL_ERROR"
	message := "internal server error"
	switch {
	case errors.Is(err, booking.ErrInvalidInput):
		status, code = http.StatusBadRequest, "INVALID_INPUT"
	case errors.Is(err, booking.ErrInvalidInterval):
		status, code = http.StatusBadRequest, "INVALID_INTERVAL"
	case errors.Is(err, booking.ErrOutsideHours):
		status, code = http.StatusBadRequest, "OUTSIDE_WORKING_HOURS"
	case errors.Is(err, booking.ErrInvalidDuration):
		status, code = http.StatusBadRequest, "INVALID_DURATION"
	case errors.Is(err, booking.ErrRoomNotFound):
		status, code = http.StatusNotFound, "ROOM_NOT_FOUND"
	case errors.Is(err, booking.ErrBookingNotFound):
		status, code = http.StatusNotFound, "BOOKING_NOT_FOUND"
	case errors.Is(err, booking.ErrConflict):
		status, code = http.StatusConflict, "BOOKING_CONFLICT"
	case errors.Is(err, booking.ErrForbidden):
		status, code = http.StatusForbidden, "FORBIDDEN"
	case errors.Is(err, booking.ErrNotActive):
		status, code = http.StatusConflict, "NOT_ACTIVE"
	case errors.Is(err, booking.ErrAlreadyStarted):
		status, code = http.StatusConflict, "ALREADY_STARTED"
	}
	if status != http.StatusInternalServerError {
		message = err.Error()
	}
	writeJSON(w, status, errorResponse{Code: code, Message: message})
}
