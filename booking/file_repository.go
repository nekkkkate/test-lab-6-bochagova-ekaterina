package booking

import (
	"context"
	"errors"
	"time"
)

type FileRepository struct{}

func NewFileRepository(path string, rooms []Room) (*FileRepository, error) {
	return &FileRepository{}, nil
}

func (r *FileRepository) Create(ctx context.Context, input CreateInput) (Booking, error) {
	return Booking{}, errors.New("not implemented")
}

func (r *FileRepository) Get(ctx context.Context, id string) (Booking, error) {
	return Booking{}, errors.New("not implemented")
}

func (r *FileRepository) List(ctx context.Context, roomID string) ([]Booking, error) {
	return nil, errors.New("not implemented")
}

func (r *FileRepository) Cancel(ctx context.Context, id, userID string, now time.Time) (Booking, error) {
	return Booking{}, errors.New("not implemented")
}
