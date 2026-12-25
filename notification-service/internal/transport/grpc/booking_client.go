package grpc_transport

import (
	"context"
	"fmt"

	bookingpb "github.com/biruk/bus-ticket/notification-service/internal/proto/booking"
)

type GRPCBookingStatusChecker struct {
	client bookingpb.BookingServiceClient
}

func NewGRPCBookingStatusChecker(client bookingpb.BookingServiceClient) *GRPCBookingStatusChecker {
	return &GRPCBookingStatusChecker{client: client}
}

func (c *GRPCBookingStatusChecker) GetBookingStatus(ctx context.Context, bookingID string) (string, error) {
	resp, err := c.client.GetBooking(ctx, &bookingpb.GetBookingRequest{BookingId: bookingID})
	if err != nil {
		return "", fmt.Errorf("failed fetching booking %s status: %w", bookingID, err)
	}
	return resp.Status, nil
}
