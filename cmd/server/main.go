package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/booking"
	"github.com/nekkkkate/test-lab-6-bochagova-ekaterina/httpapi"
)

type logNotifier struct{}

func (logNotifier) SendBookingCreated(_ context.Context, n booking.Notification) error {
	log.Printf("notification requested: user=%s booking=%s room=%s start=%s end=%s", n.UserID, n.BookingID, n.RoomID, n.StartAt.Format(time.RFC3339Nano), n.EndAt.Format(time.RFC3339Nano))
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	data := flag.String("data", "data/bookings.json", "path to bookings file")
	notificationURL := flag.String("notification-url", "", "test notification endpoint; empty means log only")
	flag.Parse()
	repository, err := booking.NewFileRepository(*data, []booking.Room{{ID: "room1", Name: "Переговорная 1"}, {ID: "room2", Name: "Переговорная 2"}})
	if err != nil {
		return err
	}
	var notifier booking.NotificationService = logNotifier{}
	if *notificationURL != "" {
		notifier = booking.NewHTTPNotifier(*notificationURL, nil)
	}
	service := booking.NewService(repository, notifier, time.Now)
	server := &http.Server{Addr: *addr, Handler: httpapi.NewHandler(service), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()
	log.Printf("booking service listening on %s", *addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-shutdownDone
	return nil
}
