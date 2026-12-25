package service

import (
	"context"
	"fmt"
	"time"

	"github.com/biruk/bus-ticket/booking-service/internal/domain"
	authpb "github.com/biruk/bus-ticket/booking-service/internal/proto/auth"
	fleetpb "github.com/biruk/bus-ticket/booking-service/internal/proto/fleet"
	notifpb "github.com/biruk/bus-ticket/booking-service/internal/proto/notification"
	"go.uber.org/zap"
)

const notificationCallTimeout = 2 * time.Second

func (s *bookingService) notifyBookingConfirmed(ctx context.Context, b *domain.Booking) {
	if s.notifClient == nil || b == nil {
		return
	}

	callCtx, cancel := context.WithTimeout(ctx, notificationCallTimeout)
	defer cancel()

	var departureTime string
	if s.fleetClient != nil && b.ScheduleID != "" {
		if sched, err := s.fleetClient.GetSchedule(callCtx, &fleetpb.GetScheduleRequest{Id: b.ScheduleID}); err == nil {
			departureTime = sched.DepartureTime
		} else {
			s.logger.Warn("failed fetching schedule for booking confirmation notification", zap.String("booking_id", b.ID), zap.Error(err))
		}
	}

	meta := map[string]string{
		"booking_id":     b.ID,
		"seat_number":    b.SeatNumber,
		"price":          fmt.Sprintf("%.2f ETB", b.Price),
		"departure_time": departureTime,
	}

	if b.UserID != "" && s.authClient != nil {
		userResp, err := s.authClient.GetUser(callCtx, &authpb.GetUserRequest{UserId: b.UserID})
		if err != nil {
			s.logger.Warn("failed fetching user for booking confirmation notification", zap.String("booking_id", b.ID), zap.Error(err))
		} else if userResp.GetUser() != nil {
			u := userResp.GetUser()
			if u.FullName != "" {
				meta["passenger_name"] = u.FullName
			}
			if u.Email != "" {
				s.enqueueBestEffort(callCtx, &notifpb.EnqueueNotificationRequest{
					UserId:         b.UserID,
					BookingId:      b.ID,
					Channel:        notifpb.Channel_CHANNEL_EMAIL,
					Type:           notifpb.NotificationType_NOTIFICATION_TYPE_BOOKING_CONFIRMED,
					Recipient:      u.Email,
					IdempotencyKey: fmt.Sprintf("booking_confirmed:%s:email", b.ID),
					Metadata:       meta,
				})
				if departureTime != "" {
					s.enqueueBestEffort(callCtx, &notifpb.EnqueueNotificationRequest{
						UserId:         b.UserID,
						BookingId:      b.ID,
						Channel:        notifpb.Channel_CHANNEL_EMAIL,
						Type:           notifpb.NotificationType_NOTIFICATION_TYPE_DEPARTURE_REMINDER,
						Recipient:      u.Email,
						IdempotencyKey: fmt.Sprintf("reminder:%s:email", b.ID),
						Metadata:       meta,
						DepartureTime:  departureTime,
					})
				}
			}
		}

		// Push notification (interface + mock on notification-service side)
		s.enqueueBestEffort(callCtx, &notifpb.EnqueueNotificationRequest{
			UserId:         b.UserID,
			BookingId:      b.ID,
			Channel:        notifpb.Channel_CHANNEL_PUSH,
			Type:           notifpb.NotificationType_NOTIFICATION_TYPE_BOOKING_CONFIRMED,
			Recipient:      b.UserID,
			IdempotencyKey: fmt.Sprintf("booking_confirmed:%s:push", b.ID),
			Metadata:       meta,
		})
	}
}

func (s *bookingService) notifyProxyBookingConfirmed(ctx context.Context, b *domain.Booking, departureTime string) {
	if s.notifClient == nil || b == nil || b.PassengerPhone == "" {
		return
	}

	callCtx, cancel := context.WithTimeout(ctx, notificationCallTimeout)
	defer cancel()

	meta := map[string]string{
		"booking_id":     b.ID,
		"passenger_name": b.PassengerName,
		"seat_number":    b.SeatNumber,
		"price":          fmt.Sprintf("%.2f ETB", b.Price),
		"departure_time": departureTime,
	}

	s.enqueueBestEffort(callCtx, &notifpb.EnqueueNotificationRequest{
		BookingId:      b.ID,
		Channel:        notifpb.Channel_CHANNEL_SMS,
		Type:           notifpb.NotificationType_NOTIFICATION_TYPE_BOOKING_CONFIRMED,
		Recipient:      b.PassengerPhone,
		IdempotencyKey: fmt.Sprintf("booking_confirmed:%s:sms", b.ID),
		Metadata:       meta,
	})

	if departureTime != "" {
		s.enqueueBestEffort(callCtx, &notifpb.EnqueueNotificationRequest{
			BookingId:      b.ID,
			Channel:        notifpb.Channel_CHANNEL_SMS,
			Type:           notifpb.NotificationType_NOTIFICATION_TYPE_DEPARTURE_REMINDER,
			Recipient:      b.PassengerPhone,
			IdempotencyKey: fmt.Sprintf("reminder:%s:sms", b.ID),
			Metadata:       meta,
			DepartureTime:  departureTime,
		})
	}
}

func (s *bookingService) notifyBookingCancelled(ctx context.Context, b *domain.Booking) {
	if s.notifClient == nil || b == nil {
		return
	}

	callCtx, cancel := context.WithTimeout(ctx, notificationCallTimeout)
	defer cancel()

	if _, err := s.notifClient.CancelBookingReminders(callCtx, &notifpb.CancelBookingRemindersRequest{
		BookingId: b.ID,
	}); err != nil {
		s.logger.Warn("failed cancelling booking reminders", zap.String("booking_id", b.ID), zap.Error(err))
	}

	meta := map[string]string{
		"booking_id":     b.ID,
		"seat_number":    b.SeatNumber,
		"passenger_name": b.PassengerName,
	}

	if b.UserID != "" && s.authClient != nil {
		userResp, err := s.authClient.GetUser(callCtx, &authpb.GetUserRequest{UserId: b.UserID})
		if err != nil {
			s.logger.Warn("failed fetching user for cancellation notification", zap.String("booking_id", b.ID), zap.Error(err))
			return
		}
		if u := userResp.GetUser(); u != nil && u.Email != "" {
			if u.FullName != "" {
				meta["passenger_name"] = u.FullName
			}
			s.enqueueBestEffort(callCtx, &notifpb.EnqueueNotificationRequest{
				UserId:         b.UserID,
				BookingId:      b.ID,
				Channel:        notifpb.Channel_CHANNEL_EMAIL,
				Type:           notifpb.NotificationType_NOTIFICATION_TYPE_BOOKING_CANCELLED,
				Recipient:      u.Email,
				IdempotencyKey: fmt.Sprintf("booking_cancelled:%s:email", b.ID),
				Metadata:       meta,
			})
		}
		return
	}

	if b.PassengerPhone != "" {
		s.enqueueBestEffort(callCtx, &notifpb.EnqueueNotificationRequest{
			BookingId:      b.ID,
			Channel:        notifpb.Channel_CHANNEL_SMS,
			Type:           notifpb.NotificationType_NOTIFICATION_TYPE_BOOKING_CANCELLED,
			Recipient:      b.PassengerPhone,
			IdempotencyKey: fmt.Sprintf("booking_cancelled:%s:sms", b.ID),
			Metadata:       meta,
		})
	}
}

func (s *bookingService) enqueueBestEffort(ctx context.Context, req *notifpb.EnqueueNotificationRequest) {
	if _, err := s.notifClient.EnqueueNotification(ctx, req); err != nil {
		s.logger.Warn("failed enqueueing notification",
			zap.String("booking_id", req.BookingId),
			zap.String("type", req.Type.String()),
			zap.String("channel", req.Channel.String()),
			zap.Error(err),
		)
	}
}
