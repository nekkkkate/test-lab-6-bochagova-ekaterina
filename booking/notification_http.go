package booking

import (
	"context"
	"errors"
	"net/http"
)

type HTTPNotifier struct {
	endpoint string
	client   *http.Client
}

func NewHTTPNotifier(endpoint string, client *http.Client) *HTTPNotifier {
	return &HTTPNotifier{endpoint: endpoint, client: client}
}

func (n *HTTPNotifier) SendBookingCreated(ctx context.Context, payload Notification) error {
	return errors.New("not implemented")
}
