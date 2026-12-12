package httpapi

import (
	"net/http"

	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/booking"
)

func NewHandler(service *booking.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not implemented", http.StatusNotImplemented)
	})
}
