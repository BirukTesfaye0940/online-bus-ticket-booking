package grpc_transport

import (
	"context"
	"testing"

	pb "github.com/biruk/bus-ticket/notification-service/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestNotificationHandler_RejectsInvalidArguments(t *testing.T) {
	h := NewNotificationHandler(nil)

	_, err := h.EnqueueNotification(context.Background(), &pb.EnqueueNotificationRequest{
		Channel: pb.Channel_CHANNEL_UNSPECIFIED,
		Type:    pb.NotificationType_NOTIFICATION_TYPE_WELCOME,
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument for unspecified channel, got %v", err)
	}

	_, err = h.EnqueueNotification(context.Background(), &pb.EnqueueNotificationRequest{
		Channel: pb.Channel_CHANNEL_EMAIL,
		Type:    pb.NotificationType_NOTIFICATION_TYPE_UNSPECIFIED,
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument for unspecified type, got %v", err)
	}

	_, err = h.CancelBookingReminders(context.Background(), &pb.CancelBookingRemindersRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument for empty booking_id, got %v", err)
	}
}
