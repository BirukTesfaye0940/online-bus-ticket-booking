package grpc_transport

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/biruk/bus-ticket/notification-service/internal/domain"
	"github.com/biruk/bus-ticket/notification-service/internal/service"
	pb "github.com/biruk/bus-ticket/notification-service/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type NotificationHandler struct {
	pb.UnimplementedNotificationServiceServer
	svc *service.NotificationService
}

func NewNotificationHandler(svc *service.NotificationService) *NotificationHandler {
	return &NotificationHandler{svc: svc}
}

func (h *NotificationHandler) EnqueueNotification(ctx context.Context, req *pb.EnqueueNotificationRequest) (*pb.EnqueueNotificationResponse, error) {
	channel, err := mapChannel(req.Channel)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	nType, err := mapNotificationType(req.Type)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	res, err := h.svc.EnqueueNotification(ctx, service.EnqueueInput{
		UserID:         req.UserId,
		BookingID:      req.BookingId,
		Channel:        channel,
		Type:           nType,
		Recipient:      req.Recipient,
		IdempotencyKey: req.IdempotencyKey,
		Metadata:       req.Metadata,
		SensitiveCode:  req.SensitiveCode,
		DepartureTime:  req.DepartureTime,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed enqueueing notification: %v", err)
	}

	return &pb.EnqueueNotificationResponse{
		Accepted:       res.Accepted,
		NotificationId: res.NotificationID,
		ScheduledCount: res.ScheduledCount,
	}, nil
}

func (h *NotificationHandler) CancelBookingReminders(ctx context.Context, req *pb.CancelBookingRemindersRequest) (*pb.CancelBookingRemindersResponse, error) {
	if req.BookingId == "" {
		return nil, status.Error(codes.InvalidArgument, "booking_id is required")
	}

	cancelled, err := h.svc.CancelBookingReminders(ctx, req.BookingId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed cancelling booking reminders: %v", err)
	}

	return &pb.CancelBookingRemindersResponse{
		CancelledCount: cancelled,
	}, nil
}

func (h *NotificationHandler) ListUserNotifications(ctx context.Context, req *pb.ListUserNotificationsRequest) (*pb.ListNotificationsResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}

	items, err := h.svc.ListUserNotifications(ctx, req.UserId, req.Limit, req.Offset)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed listing notifications: %v", err)
	}
	return &pb.ListNotificationsResponse{Notifications: toProtoNotifications(items)}, nil
}

func (h *NotificationHandler) ListFailedNotifications(ctx context.Context, req *pb.ListFailedNotificationsRequest) (*pb.ListNotificationsResponse, error) {
	items, err := h.svc.ListFailedNotifications(ctx, req.Limit, req.Offset)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed listing failed notifications: %v", err)
	}
	return &pb.ListNotificationsResponse{Notifications: toProtoNotifications(items)}, nil
}

func (h *NotificationHandler) RetryNotification(ctx context.Context, req *pb.RetryNotificationRequest) (*pb.RetryNotificationResponse, error) {
	if req.NotificationId == "" {
		return nil, status.Error(codes.InvalidArgument, "notification_id is required")
	}

	n, err := h.svc.RetryNotification(ctx, req.NotificationId)
	if err != nil {
		if errors.Is(err, domain.ErrNotificationNotFound) {
			return nil, status.Error(codes.NotFound, "notification not found")
		}
		if errors.Is(err, domain.ErrNotificationNotRetryable) {
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		}
		return nil, status.Errorf(codes.Internal, "failed retrying notification: %v", err)
	}

	return &pb.RetryNotificationResponse{
		Queued:       true,
		Notification: toProtoNotification(n),
	}, nil
}

func toProtoNotifications(items []*domain.Notification) []*pb.NotificationRecord {
	res := make([]*pb.NotificationRecord, len(items))
	for i, n := range items {
		res[i] = toProtoNotification(n)
	}
	return res
}

func toProtoNotification(n *domain.Notification) *pb.NotificationRecord {
	rec := &pb.NotificationRecord{
		Id:         n.ID,
		UserId:     n.UserID,
		BookingId:  n.BookingID,
		Channel:    toProtoChannel(n.Channel),
		Type:       toProtoType(n.Type),
		Recipient:  n.Recipient,
		Metadata:   domain.SanitizeMetadata(n.Metadata),
		Status:     string(n.Status),
		RetryCount: n.RetryCount,
		LastError:  n.LastError,
		CreatedAt:  n.CreatedAt.Format(time.RFC3339),
	}
	if n.ScheduledAt != nil {
		rec.ScheduledAt = n.ScheduledAt.Format(time.RFC3339)
	}
	if n.SentAt != nil {
		rec.SentAt = n.SentAt.Format(time.RFC3339)
	}
	return rec
}

func toProtoChannel(c domain.Channel) pb.Channel {
	switch c {
	case domain.ChannelEmail:
		return pb.Channel_CHANNEL_EMAIL
	case domain.ChannelSMS:
		return pb.Channel_CHANNEL_SMS
	case domain.ChannelPush:
		return pb.Channel_CHANNEL_PUSH
	default:
		return pb.Channel_CHANNEL_UNSPECIFIED
	}
}

func toProtoType(t domain.NotificationType) pb.NotificationType {
	switch t {
	case domain.TypeEmailVerification:
		return pb.NotificationType_NOTIFICATION_TYPE_EMAIL_VERIFICATION
	case domain.TypeWelcome:
		return pb.NotificationType_NOTIFICATION_TYPE_WELCOME
	case domain.TypeBookingConfirmed:
		return pb.NotificationType_NOTIFICATION_TYPE_BOOKING_CONFIRMED
	case domain.TypeBookingCancelled:
		return pb.NotificationType_NOTIFICATION_TYPE_BOOKING_CANCELLED
	case domain.TypeDepartureReminder:
		return pb.NotificationType_NOTIFICATION_TYPE_DEPARTURE_REMINDER
	default:
		return pb.NotificationType_NOTIFICATION_TYPE_UNSPECIFIED
	}
}

func mapChannel(c pb.Channel) (domain.Channel, error) {
	switch c {
	case pb.Channel_CHANNEL_EMAIL:
		return domain.ChannelEmail, nil
	case pb.Channel_CHANNEL_SMS:
		return domain.ChannelSMS, nil
	case pb.Channel_CHANNEL_PUSH:
		return domain.ChannelPush, nil
	default:
		return "", fmt.Errorf("unsupported channel: %s", c.String())
	}
}

func mapNotificationType(t pb.NotificationType) (domain.NotificationType, error) {
	switch t {
	case pb.NotificationType_NOTIFICATION_TYPE_EMAIL_VERIFICATION:
		return domain.TypeEmailVerification, nil
	case pb.NotificationType_NOTIFICATION_TYPE_WELCOME:
		return domain.TypeWelcome, nil
	case pb.NotificationType_NOTIFICATION_TYPE_BOOKING_CONFIRMED:
		return domain.TypeBookingConfirmed, nil
	case pb.NotificationType_NOTIFICATION_TYPE_BOOKING_CANCELLED:
		return domain.TypeBookingCancelled, nil
	case pb.NotificationType_NOTIFICATION_TYPE_DEPARTURE_REMINDER:
		return domain.TypeDepartureReminder, nil
	default:
		return "", fmt.Errorf("unsupported notification type: %s", t.String())
	}
}
