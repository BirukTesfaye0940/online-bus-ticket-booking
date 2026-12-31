package service

import (
	"context"
	"errors"
	"testing"

	"github.com/biruk/bus-ticket/booking-service/internal/domain"
	authpb "github.com/biruk/bus-ticket/booking-service/internal/proto/auth"
	fleetpb "github.com/biruk/bus-ticket/booking-service/internal/proto/fleet"
	notifpb "github.com/biruk/bus-ticket/booking-service/internal/proto/notification"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

type fakeAuthClient struct {
	authpb.AuthServiceClient
	user *authpb.User
	err  error
}

func (f *fakeAuthClient) GetUser(ctx context.Context, in *authpb.GetUserRequest, opts ...grpc.CallOption) (*authpb.GetUserResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &authpb.GetUserResponse{User: f.user}, nil
}

type fakeNotifClient struct {
	notifpb.NotificationServiceClient
	enqueued        []*notifpb.EnqueueNotificationRequest
	cancelledRemIDs []string
	enqueueErr      error
	cancelErr       error
}

func (f *fakeNotifClient) EnqueueNotification(ctx context.Context, in *notifpb.EnqueueNotificationRequest, opts ...grpc.CallOption) (*notifpb.EnqueueNotificationResponse, error) {
	if f.enqueueErr != nil {
		return nil, f.enqueueErr
	}
	f.enqueued = append(f.enqueued, in)
	return &notifpb.EnqueueNotificationResponse{Accepted: true}, nil
}

func (f *fakeNotifClient) CancelBookingReminders(ctx context.Context, in *notifpb.CancelBookingRemindersRequest, opts ...grpc.CallOption) (*notifpb.CancelBookingRemindersResponse, error) {
	if f.cancelErr != nil {
		return nil, f.cancelErr
	}
	f.cancelledRemIDs = append(f.cancelledRemIDs, in.BookingId)
	return &notifpb.CancelBookingRemindersResponse{CancelledCount: 1}, nil
}

func TestConfirmBooking_Notifications(t *testing.T) {
	t.Run("enqueues email receipt, reminder, and push on transition", func(t *testing.T) {
		repo := &fakeBookingRepo{
			confirmFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				return &domain.Booking{ID: bookingID, UserID: "u-1", ScheduleID: "s-1", SeatNumber: "A1", Price: 900, Status: "CONFIRMED"}, nil
			},
		}
		fleet := &fakeFleetClient{sched: &fleetpb.ScheduleResponse{Id: "s-1", DepartureTime: "2026-12-30T06:00:00Z"}}
		auth := &fakeAuthClient{user: &authpb.User{Id: "u-1", Email: "y@example.com", FullName: "Yonas"}}
		notif := &fakeNotifClient{}

		svc := WithNotifications(NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, fleet), auth, notif, zap.NewNop())
		b, err := svc.ConfirmBooking(context.Background(), "b-1", "u-1")
		if err != nil || b.Status != "CONFIRMED" {
			t.Fatalf("unexpected result: b=%+v err=%v", b, err)
		}
		if len(notif.enqueued) != 3 {
			t.Fatalf("expected 3 notifications (email confirmed, email reminder, push confirmed), got %d", len(notif.enqueued))
		}
	})

	t.Run("duplicate confirmation does not re-enqueue notifications", func(t *testing.T) {
		repo := &fakeBookingRepo{
			confirmFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				return nil, domain.ErrBookingTransitionFailed
			},
			getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				return &domain.Booking{ID: bookingID, UserID: "u-1", Status: "CONFIRMED"}, nil
			},
		}
		notif := &fakeNotifClient{}
		svc := WithNotifications(NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{}), &fakeAuthClient{}, notif, zap.NewNop())

		_, err := svc.ConfirmBooking(context.Background(), "b-1", "u-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(notif.enqueued) != 0 {
			t.Fatalf("expected 0 notifications on duplicate confirm, got %d", len(notif.enqueued))
		}
	})

	t.Run("notification failure does not fail confirmation", func(t *testing.T) {
		repo := &fakeBookingRepo{
			confirmFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				return &domain.Booking{ID: bookingID, UserID: "u-1", ScheduleID: "s-1", Status: "CONFIRMED"}, nil
			},
		}
		fleet := &fakeFleetClient{sched: &fleetpb.ScheduleResponse{Id: "s-1", DepartureTime: "2026-12-30T06:00:00Z"}}
		auth := &fakeAuthClient{user: &authpb.User{Id: "u-1", Email: "y@example.com"}}
		notif := &fakeNotifClient{enqueueErr: errors.New("notification service down")}

		svc := WithNotifications(NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, fleet), auth, notif, zap.NewNop())
		b, err := svc.ConfirmBooking(context.Background(), "b-1", "u-1")
		if err != nil || b.Status != "CONFIRMED" {
			t.Fatalf("booking confirmation must succeed even if notifications fail: b=%+v err=%v", b, err)
		}
	})
}

func TestProxyBooking_EnqueuesSMSReceiptAndReminder(t *testing.T) {
	repo := &fakeBookingRepo{
		createFn: func(ctx context.Context, userID, scheduleID, companyID, seatNumber, status string, price float64, passengerName, passengerPhone, proxyBookedBy string) (*domain.Booking, error) {
			return &domain.Booking{ID: "b-proxy", ScheduleID: scheduleID, SeatNumber: seatNumber, Status: status, Price: price, PassengerName: passengerName, PassengerPhone: passengerPhone}, nil
		},
	}
	fleet := &fakeFleetClient{sched: &fleetpb.ScheduleResponse{Id: "s-1", Price: 750, DepartureTime: "2026-12-30T08:00:00Z", CompanyId: "c-1"}}
	notif := &fakeNotifClient{}

	svc := WithNotifications(NewBookingService(repo, &fakeRedisLock{acquireResult: true}, &fakePaymentClient{}, fleet), nil, notif, zap.NewNop())
	_, err := svc.ProxyBooking(context.Background(), "s-1", "c-1", "B1", "Abebe", "+251911000000", "staff-1", 750, "ROLE_STAFF")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(notif.enqueued) != 2 {
		t.Fatalf("expected 2 SMS notifications (receipt + reminder), got %d", len(notif.enqueued))
	}
	for _, req := range notif.enqueued {
		if req.Channel != notifpb.Channel_CHANNEL_SMS || req.Recipient != "+251911000000" {
			t.Fatalf("expected SMS to proxy phone, got %+v", req)
		}
	}
}

func TestCancelBooking_CancelsRemindersAndNotifiesBestEffort(t *testing.T) {
	repo := &fakeBookingRepo{
		getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return &domain.Booking{ID: bookingID, UserID: "u-1", ScheduleID: "s-1", SeatNumber: "A1", Status: "CONFIRMED"}, nil
		},
		cancelFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return &domain.Booking{ID: bookingID, UserID: "u-1", ScheduleID: "s-1", SeatNumber: "A1", Status: "CANCELLED"}, nil
		},
	}
	auth := &fakeAuthClient{user: &authpb.User{Id: "u-1", Email: "y@example.com", FullName: "Yonas"}}
	notif := &fakeNotifClient{}

	svc := WithNotifications(NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{}), auth, notif, zap.NewNop())
	b, err := svc.CancelBooking(context.Background(), "b-1", "u-1", "ROLE_PASSENGER", "")
	if err != nil || b.Status != "CANCELLED" {
		t.Fatalf("unexpected result: b=%+v err=%v", b, err)
	}
	if len(notif.cancelledRemIDs) != 1 || notif.cancelledRemIDs[0] != "b-1" {
		t.Fatalf("expected CancelBookingReminders for b-1, got %v", notif.cancelledRemIDs)
	}
	if len(notif.enqueued) != 1 || notif.enqueued[0].Type != notifpb.NotificationType_NOTIFICATION_TYPE_BOOKING_CANCELLED {
		t.Fatalf("expected 1 BOOKING_CANCELLED notification, got %+v", notif.enqueued)
	}

	// Failure in notification service must still let cancellation succeed.
	notifFail := &fakeNotifClient{cancelErr: errors.New("down"), enqueueErr: errors.New("down")}
	svcFail := WithNotifications(NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{}), auth, notifFail, zap.NewNop())
	b2, err := svcFail.CancelBooking(context.Background(), "b-1", "u-1", "ROLE_PASSENGER", "")
	if err != nil || b2.Status != "CANCELLED" {
		t.Fatalf("cancellation must succeed even when notification-service fails: b=%+v err=%v", b2, err)
	}
}
