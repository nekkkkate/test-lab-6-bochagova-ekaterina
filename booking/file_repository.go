package booking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

// FileRepository serializes operations within one shared instance.
// A file must not be opened by multiple live repository instances/processes.
type FileRepository struct {
	mu   sync.RWMutex
	path string
	data fileData
}

type fileData struct {
	Rooms    []Room             `json:"rooms"`
	Bookings map[string]Booking `json:"bookings"`
	NextID   uint64             `json:"next_id"`
}

func NewFileRepository(path string, rooms []Room) (*FileRepository, error) {
	r := &FileRepository{path: path}
	contents, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(contents, &r.data); err != nil {
			return nil, fmt.Errorf("read bookings: %w", err)
		}
		if r.data.Bookings == nil || len(r.data.Rooms) == 0 {
			return nil, errors.New("invalid bookings file: rooms and bookings are required")
		}
		return r, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read bookings: %w", err)
	}
	if len(rooms) == 0 {
		return nil, errors.New("at least one room is required")
	}
	r.data = fileData{Rooms: append([]Room(nil), rooms...), Bookings: make(map[string]Booking)}
	seen := make(map[string]bool)
	for _, room := range rooms {
		if room.ID == "" || seen[room.ID] {
			return nil, errors.New("room IDs must be non-empty and unique")
		}
		seen[room.ID] = true
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	if err := r.write(r.data); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *FileRepository) Create(ctx context.Context, input CreateInput) (Booking, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Booking{}, err
	}
	if !r.hasRoom(input.RoomID) {
		return Booking{}, ErrRoomNotFound
	}
	for _, b := range r.data.Bookings {
		if b.RoomID == input.RoomID && b.Status == Active && Overlaps(b.StartAt, b.EndAt, input.StartAt, input.EndAt) {
			return Booking{}, ErrConflict
		}
	}
	next := r.data
	next.Bookings = maps.Clone(r.data.Bookings)
	var id string
	for {
		next.NextID++
		id = "booking-" + strconv.FormatUint(next.NextID, 10)
		if _, exists := next.Bookings[id]; !exists {
			break
		}
	}
	b := Booking{ID: id, RoomID: input.RoomID, UserID: input.UserID, StartAt: input.StartAt, EndAt: input.EndAt, Status: Active}
	next.Bookings[b.ID] = b
	if err := r.write(next); err != nil {
		return Booking{}, err
	}
	r.data = next
	return b, nil
}

func (r *FileRepository) Get(ctx context.Context, id string) (Booking, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return Booking{}, err
	}
	b, ok := r.data.Bookings[id]
	if !ok {
		return Booking{}, ErrBookingNotFound
	}
	return b, nil
}

func (r *FileRepository) List(ctx context.Context, roomID string) ([]Booking, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !r.hasRoom(roomID) {
		return nil, ErrRoomNotFound
	}
	result := make([]Booking, 0)
	for _, b := range r.data.Bookings {
		if b.RoomID == roomID {
			result = append(result, b)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].StartAt.Equal(result[j].StartAt) {
			return result[i].ID < result[j].ID
		}
		return result[i].StartAt.Before(result[j].StartAt)
	})
	return result, nil
}

func (r *FileRepository) Cancel(ctx context.Context, id, userID string, now time.Time) (Booking, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Booking{}, err
	}
	b, ok := r.data.Bookings[id]
	if !ok {
		return Booking{}, ErrBookingNotFound
	}
	if err := ValidateCancellation(b, userID, now); err != nil {
		return Booking{}, err
	}
	b.Status = Cancelled
	next := r.data
	next.Bookings = maps.Clone(r.data.Bookings)
	next.Bookings[id] = b
	if err := r.write(next); err != nil {
		return Booking{}, err
	}
	r.data = next
	return b, nil
}

func (r *FileRepository) hasRoom(id string) bool {
	for _, room := range r.data.Rooms {
		if room.ID == id {
			return true
		}
	}
	return false
}

// Write a complete snapshot before publishing it in memory. Rename ensures
// readers reopening the file never observe a partially written JSON document.
func (r *FileRepository) write(data fileData) error {
	f, err := os.CreateTemp(filepath.Dir(r.path), ".bookings-*.tmp")
	if err != nil {
		return fmt.Errorf("save bookings: %w", err)
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := json.NewEncoder(f).Encode(data); err != nil {
		return fmt.Errorf("encode bookings: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("sync bookings: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close bookings: %w", err)
	}
	if err := os.Rename(f.Name(), r.path); err != nil {
		return fmt.Errorf("replace bookings: %w", err)
	}
	return nil
}
