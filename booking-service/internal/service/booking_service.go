package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/biruk/bus-ticket/booking-service/internal/domain"
	authpb "github.com/biruk/bus-ticket/booking-service/internal/proto/auth"
	fleetpb "github.com/biruk/bus-ticket/booking-service/internal/proto/fleet"
	notifpb "github.com/biruk/bus-ticket/booking-service/internal/proto/notification"
	"github.com/biruk/bus-ticket/booking-service/internal/repository"
	pb "github.com/biruk/bus-ticket/booking-service/proto"
	"go.uber.org/zap"
)

type bookingService struct {
	repo          domain.BookingRepository
	redisLock     repository.RedisLock
	paymentClient pb.PaymentServiceClient
	fleetClient   fleetpb.FleetServiceClient
	authClient    authpb.AuthServiceClient
	notifClient   notifpb.NotificationServiceClient
	logger        *zap.Logger
}

func NewBookingService(repo domain.BookingRepository, rLock repository.RedisLock, pc pb.PaymentServiceClient, fc fleetpb.FleetServiceClient) domain.BookingService {
	return &bookingService{
		repo:          repo,
		redisLock:     rLock,
		paymentClient: pc,
		fleetClient:   fc,
		logger:        zap.NewNop(),
	}
}

// WithNotifications attaches optional auth and notification gRPC clients for best-effort event delivery.
func WithNotifications(svc domain.BookingService, authClient authpb.AuthServiceClient, notifClient notifpb.NotificationServiceClient, logger *zap.Logger) domain.BookingService {
	if bs, ok := svc.(*bookingService); ok {
		bs.authClient = authClient
		bs.notifClient = notifClient
		if logger != nil {
			bs.logger = logger
		}
	}
	return svc
}

func (s *bookingService) InitiateBooking(ctx context.Context, userID, scheduleID, companyID, seatNumber string, price float64) (*domain.Booking, string, error) {
	// 1. Price Integrity: Fetch real price from Fleet Service
	sched, err := s.fleetClient.GetSchedule(ctx, &fleetpb.GetScheduleRequest{Id: scheduleID})
	if err != nil {
		return nil, "", fmt.Errorf("failed to verify schedule price: %w", err)
	}

	officialPrice := sched.Price
	if price != 0 && price != officialPrice {
		return nil, "", fmt.Errorf("price mismatch: provided %.2f, official %.2f", price, officialPrice)
	}

	lockKey := fmt.Sprintf("seat_lock:%s:%s", scheduleID, seatNumber)

	// 2. Acquire Redis Lock (10 minute hold)
	locked, err := s.redisLock.AcquireLock(ctx, lockKey, 10*time.Minute)
	if err != nil {
		return nil, "", fmt.Errorf("system error acquiring lock: %w", err)
	}
	if !locked {
		return nil, "", fmt.Errorf("seat already locked or taken by another user")
	}

	// 3. Insert PENDING booking to Postgres safely (No passenger name for self-service init)
	booking, err := s.repo.CreateBooking(ctx, userID, scheduleID, companyID, seatNumber, "PENDING", officialPrice, "", "", "")
	if err != nil {
		_ = s.redisLock.ReleaseLock(ctx, lockKey)
		return nil, "", fmt.Errorf("failed to record pending database entry: %w", err)
	}

	// 4. Initiate PaymentIntent Generation via Payment Service using the official fleet price
	payReq := &pb.CreatePaymentIntentRequest{
		UserId:    userID,
		BookingId: booking.ID,
		Amount:    officialPrice,
	}

	payRes, err := s.paymentClient.CreatePaymentIntent(ctx, payReq)
	if err != nil {
		s.repo.UpdateBookingStatus(context.Background(), booking.ID, "FAILED")
		_ = s.redisLock.ReleaseLock(context.Background(), lockKey)
		return nil, "", fmt.Errorf("payment intent failed upstream: %v", err)
	}

	return booking, payRes.ClientSecret, nil
}

func (s *bookingService) GetBooking(ctx context.Context, bookingID string) (*domain.Booking, error) {
	return s.repo.GetBooking(ctx, bookingID)
}

func (s *bookingService) ConfirmBooking(ctx context.Context, bookingID, userID string) (*domain.Booking, error) {
	b, err := s.repo.ConfirmBooking(ctx, bookingID)
	if err == nil {
		// Emit receipt & departure reminders only on PENDING -> CONFIRMED transition.
		s.notifyBookingConfirmed(ctx, b)
		return b, nil
	}
	if !errors.Is(err, domain.ErrBookingTransitionFailed) {
		return nil, err
	}

	// Guarded update matched 0 rows; inspect current state for idempotency / conflict handling.
	existing, getErr := s.repo.GetBooking(ctx, bookingID)
	if getErr != nil {
		return nil, getErr
	}

	switch existing.Status {
	case "CONFIRMED", "BOARDED":
		// Repeated webhook or already-boarded passenger: stay idempotent and never downgrade status.
		return existing, nil
	default:
		// EXPIRED, CANCELLED, FAILED, etc.: do not overwrite.
		return nil, fmt.Errorf("%w: %s", domain.ErrBookingNotConfirmable, existing.Status)
	}
}

func (s *bookingService) BoardPassenger(ctx context.Context, bookingID, staffID string) (*domain.Booking, error) {
	b, err := s.repo.BoardPassenger(ctx, bookingID, staffID)
	if err != nil {
		if errors.Is(err, domain.ErrBookingTransitionFailed) {
			existing, getErr := s.repo.GetBooking(ctx, bookingID)
			if getErr != nil {
				return nil, getErr
			}
			return nil, fmt.Errorf("%w: %s", domain.ErrBookingNotBoardable, existing.Status)
		}
		return nil, err
	}
	return b, nil
}

func (s *bookingService) ProxyBooking(ctx context.Context, scheduleID, companyID, seatNumber, passengerName, passengerPhone, staffID string, price float64) (*domain.Booking, error) {
	// 1. Price Integrity: Fetch real price from Fleet Service
	sched, err := s.fleetClient.GetSchedule(ctx, &fleetpb.GetScheduleRequest{Id: scheduleID})
	if err != nil {
		return nil, fmt.Errorf("failed to verify schedule price: %w", err)
	}
	
	// Enforce Price Integrity
	officialPrice := sched.Price
	if price != officialPrice {
		return nil, fmt.Errorf("price mismatch: provided %.2f, official %.2f", price, officialPrice)
	}

	lockKey := fmt.Sprintf("seat_lock:%s:%s", scheduleID, seatNumber)

	// 2. Staff bookings still require locks to prevent race conditions
	locked, err := s.redisLock.AcquireLock(ctx, lockKey, 10*time.Minute)
	if err != nil {
		return nil, fmt.Errorf("lock error: %w", err)
	}
	if !locked {
		return nil, errors.New("seat already taken")
	}

	// 3. Create booking as 'CONFIRMED' directly (assuming cash collected)
	booking, err := s.repo.CreateBooking(ctx, "", scheduleID, companyID, seatNumber, "CONFIRMED", officialPrice, passengerName, passengerPhone, staffID)
	if err != nil {
		_ = s.redisLock.ReleaseLock(ctx, lockKey)
		return nil, err
	}

	s.notifyProxyBookingConfirmed(ctx, booking, sched.DepartureTime)
	return booking, nil
}

func (s *bookingService) CancelBooking(ctx context.Context, bookingID, userID, role, companyID string) (*domain.Booking, error) {
	existing, err := s.repo.GetBooking(ctx, bookingID)
	if err != nil {
		return nil, err
	}

	if !canCancelBooking(existing, userID, role, companyID) {
		return nil, domain.ErrForbidden
	}

	if existing.Status != "PENDING" && existing.Status != "CONFIRMED" {
		return nil, fmt.Errorf("%w: %s", domain.ErrBookingNotCancellable, existing.Status)
	}

	cancelled, err := s.repo.CancelBooking(ctx, bookingID)
	if err != nil {
		if errors.Is(err, domain.ErrBookingTransitionFailed) {
			return nil, fmt.Errorf("%w: %s", domain.ErrBookingNotCancellable, existing.Status)
		}
		return nil, err
	}

	lockKey := fmt.Sprintf("seat_lock:%s:%s", existing.ScheduleID, existing.SeatNumber)
	_ = s.redisLock.ReleaseLock(ctx, lockKey)

	s.notifyBookingCancelled(ctx, cancelled)
	return cancelled, nil
}

func (s *bookingService) ExpireStalePendingBookings(ctx context.Context, olderThan time.Duration) (int, error) {
	expired, err := s.repo.ExpireStalePendingBookings(ctx, olderThan)
	if err != nil {
		return 0, err
	}

	for _, b := range expired {
		lockKey := fmt.Sprintf("seat_lock:%s:%s", b.ScheduleID, b.SeatNumber)
		_ = s.redisLock.ReleaseLock(ctx, lockKey)

		// Cancel the Stripe PaymentIntent best-effort with a short timeout.
		if s.paymentClient != nil {
			payCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			_, _ = s.paymentClient.CancelPaymentIntent(payCtx, &pb.CancelPaymentIntentRequest{
				BookingId: b.ID,
			})
			cancel()
		}
	}

	return len(expired), nil
}

func canCancelBooking(b *domain.Booking, userID, role, companyID string) bool {
	if b.UserID != "" && userID != "" && b.UserID == userID {
		return true
	}
	if role == "ROLE_SUPER_ADMIN" {
		return true
	}
	if (role == "ROLE_STAFF" || role == "ROLE_BUS_WORKER_ADMIN") && companyID != "" && b.CompanyID == companyID {
		return true
	}
	return false
}

func (s *bookingService) ListUserBookings(ctx context.Context, userID string, limit, offset int32) ([]*domain.Booking, error) {
	return s.repo.ListUserBookings(ctx, userID, limit, offset)
}

func (s *bookingService) GetBoardingManifest(ctx context.Context, scheduleID string) ([]*domain.Booking, error) {
	return s.repo.GetBoardingManifest(ctx, scheduleID)
}

func (s *bookingService) GetMetrics(ctx context.Context, companyID string) (*domain.BookingMetrics, error) {
	return s.repo.GetMetrics(ctx, companyID)
}
