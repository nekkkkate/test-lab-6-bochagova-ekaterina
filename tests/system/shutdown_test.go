package system_test

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSystemShutdownWaitsForActiveRequest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix process signals")
	}
	binary := filepath.Join(t.TempDir(), "server")
	build := exec.Command("go", "build", "-o", binary, "../../cmd/server")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	released := false
	notifier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		select {
		case <-release:
			w.WriteHeader(http.StatusNoContent)
		case <-r.Context().Done():
		}
	}))
	defer notifier.Close()
	defer func() {
		if !released {
			close(release)
		}
	}()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-addr", addr, "-data", filepath.Join(t.TempDir(), "bookings.json"), "-notification-url", notifier.URL)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	var waitErr error
	go func() { waitErr = cmd.Wait(); close(exited) }()
	defer func() { _ = cmd.Process.Kill(); <-exited }()
	client := &http.Client{Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	url := "http://" + addr
	readyDeadline := time.Now().Add(5 * time.Second)
	for {
		response, err := client.Get(url + "/rooms/room1/bookings")
		if err == nil {
			response.Body.Close()
			break
		}
		if time.Now().After(readyDeadline) {
			t.Fatalf("server did not start: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	result := make(chan error, 1)
	go func() {
		response, err := client.Post(url+"/bookings", "application/json", strings.NewReader(requestJSON))
		if err == nil {
			_, _ = io.Copy(io.Discard, response.Body)
			response.Body.Close()
			if response.StatusCode != http.StatusCreated {
				err = &unexpectedStatus{response.StatusCode}
			}
		}
		result <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("notification did not start")
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
		t.Fatal("server exited before its active booking request completed")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	released = true
	if err := <-result; err != nil {
		t.Fatalf("active request was interrupted: %v", err)
	}
	select {
	case <-exited:
		if waitErr != nil {
			t.Fatalf("server exit: %v", waitErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop after the request completed")
	}
}

type unexpectedStatus struct{ status int }

func (e *unexpectedStatus) Error() string { return http.StatusText(e.status) }
