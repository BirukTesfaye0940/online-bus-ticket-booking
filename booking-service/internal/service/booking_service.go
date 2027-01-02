package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/biruk/bus-ticket/booking-service/internal/domain"
	authpb "github.com/biruk/bus-ticket/booking-service/internal/proto/auth"
	fleetpb "github.com/biruk/bus-ticket/booking-service/internal/proto/fleet"
	notifpb "github.com/biruk/bus-ticket/booking-service/internal/proto/notification"
	"github.com/biruk/bus-ticket/booking-service/internal/repository"
	pb "github.com/biruk/bus-ticket/booking-service/proto"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

const maxSeatsPerBatch = 6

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
		return nil, "", fmt.Errorf("%w: provided %.2f, official %.2f", domain.ErrPriceMismatch, price, officialPrice)
	}
	if companyID == "" && sched.CompanyId != "" {
		companyID = sched.CompanyId
	}

	lockKey := fmt.Sprintf("seat_lock:%s:%s", scheduleID, seatNumber)

	// 2. Acquire Redis Lock (10 minute hold)
	locked, err := s.redisLock.AcquireLock(ctx, lockKey, 10*time.Minute)
	if err != nil {
		return nil, "", fmt.Errorf("system error acquiring lock: %w", err)
	}
	if !locked {
		return nil, "", domain.ErrSeatTaken
	}

	// 3. Insert PENDING booking to Postgres safely (No passenger name for self-service init)
	booking, err := s.repo.CreateBooking(ctx, userID, scheduleID, companyID, seatNumber, "PENDING", officialPrice, "", "", "")
	if err != nil {
		_ = s.redisLock.ReleaseLock(ctx, lockKey)
		if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "23505") {
			return nil, "", domain.ErrSeatTaken
		}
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

func (s *bookingService) InitiateBatchBooking(ctx context.Context, userID, scheduleID, companyID string, seatNumbers []string, price float64) (*domain.BatchBookingResult, error) {
	seen := make(map[string]struct{}, len(seatNumbers))
	normalized := make([]string, 0, len(seatNumbers))
	for _, raw := range seatNumbers {
		seat := strings.ToUpper(strings.TrimSpace(raw))
		if seat == "" {
			continue
		}
		if _, ok := seen[seat]; !ok {
			seen[seat] = struct{}{}
			normalized = append(normalized, seat)
		}
	}
	if len(normalized) == 0 || len(normalized) > maxSeatsPerBatch {
		return nil, fmt.Errorf("%w: select between 1 and %d seats", domain.ErrInvalidSeatSelection, maxSeatsPerBatch)
	}
	sort.Strings(normalized) // Prevent distributed lock deadlocks across concurrent requests.

	sched, err := s.fleetClient.GetSchedule(ctx, &fleetpb.GetScheduleRequest{Id: scheduleID})
	if err != nil {
		return nil, fmt.Errorf("failed to verify schedule price: %w", err)
	}

	officialPrice := sched.Price
	if price != 0 && price != officialPrice && price != officialPrice*float64(len(normalized)) {
		return nil, fmt.Errorf("%w: provided %.2f, official %.2f", domain.ErrPriceMismatch, price, officialPrice)
	}
	if companyID == "" && sched.CompanyId != "" {
		companyID = sched.CompanyId
	}

	acquiredLocks := make([]string, 0, len(normalized))
	releaseAllLocks := func() {
		for _, k := range acquiredLocks {
			_ = s.redisLock.ReleaseLock(context.Background(), k)
		}
	}

	for _, seat := range normalized {
		lockKey := fmt.Sprintf("seat_lock:%s:%s", scheduleID, seat)
		locked, err := s.redisLock.AcquireLock(ctx, lockKey, 10*time.Minute)
		if err != nil {
			releaseAllLocks()
			return nil, fmt.Errorf("system error acquiring lock: %w", err)
		}
		if !locked {
			releaseAllLocks()
			return nil, fmt.Errorf("%w: seat %s is already locked or booked", domain.ErrSeatTaken, seat)
		}
		acquiredLocks = append(acquiredLocks, lockKey)
	}

	groupID := uuid.New().String()
	bookings := make([]*domain.Booking, 0, len(normalized))
	for _, seat := range normalized {
		b, err := s.repo.CreateBookingWithGroup(ctx, userID, scheduleID, companyID, seat, "PENDING", officialPrice, "", "", "", groupID)
		if err != nil {
			for _, created := range bookings {
				_, _ = s.repo.UpdateBookingStatus(context.Background(), created.ID, "FAILED")
			}
			releaseAllLocks()
			if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "23505") {
				return nil, fmt.Errorf("%w: seat %s is already booked", domain.ErrSeatTaken, seat)
			}
			return nil, fmt.Errorf("failed to record pending booking: %w", err)
		}
		bookings = append(bookings, b)
	}

	totalPrice := officialPrice * float64(len(bookings))
	payRes, err := s.paymentClient.CreatePaymentIntent(ctx, &pb.CreatePaymentIntentRequest{
		UserId:    userID,
		BookingId: groupID,
		Amount:    totalPrice,
	})
	if err != nil {
		for _, created := range bookings {
			_, _ = s.repo.UpdateBookingStatus(context.Background(), created.ID, "FAILED")
		}
		releaseAllLocks()
		return nil, fmt.Errorf("payment intent failed upstream: %v", err)
	}

	return &domain.BatchBookingResult{
		GroupID:      groupID,
		Bookings:     bookings,
		TotalPrice:   totalPrice,
		ClientSecret: payRes.ClientSecret,
	}, nil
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
		if errors.Is(getErr, domain.ErrBookingNotFound) {
			// Check if bookingID is a batch group_id from a multi-seat PaymentIntent.
			groupBookings, grpErr := s.repo.GetBookingsByGroupID(ctx, bookingID)
			if grpErr == nil && len(groupBookings) > 0 {
				return s.confirmGroupBookings(ctx, groupBookings)
			}
		}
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

func (s *bookingService) confirmGroupBookings(ctx context.Context, group []*domain.Booking) (*domain.Booking, error) {
	var first *domain.Booking
	for _, item := range group {
		b, err := s.repo.ConfirmBooking(ctx, item.ID)
		if err == nil {
			s.notifyBookingConfirmed(ctx, b)
			if first == nil {
				first = b
			}
			continue
		}
		if !errors.Is(err, domain.ErrBookingTransitionFailed) {
			return nil, err
		}
		existing, getErr := s.repo.GetBooking(ctx, item.ID)
		if getErr != nil {
			return nil, getErr
		}
		switch existing.Status {
		case "CONFIRMED", "BOARDED":
			if first == nil {
				first = existing
			}
		default:
			return nil, fmt.Errorf("%w: %s", domain.ErrBookingNotConfirmable, existing.Status)
		}
	}
	return first, nil
}

func (s *bookingService) BoardPassenger(ctx context.Context, bookingID, staffID, callerCompanyID, role string) (*domain.Booking, error) {
	existing, err := s.repo.GetBooking(ctx, bookingID)
	if err != nil {
		if errors.Is(err, domain.ErrBookingNotFound) {
			groupBookings, grpErr := s.repo.GetBookingsByGroupID(ctx, bookingID)
			if grpErr == nil && len(groupBookings) > 0 {
				return s.boardGroupBookings(ctx, "", groupBookings, staffID, callerCompanyID, role)
			}
		}
		return nil, err
	}

	if role == "ROLE_STAFF" || role == "ROLE_BUS_WORKER_ADMIN" {
		if callerCompanyID == "" || existing.CompanyID == "" || existing.CompanyID != callerCompanyID {
			return nil, domain.ErrForbidden
		}
	}

	if existing.GroupID != "" {
		groupBookings, grpErr := s.repo.GetBookingsByGroupID(ctx, existing.GroupID)
		if grpErr == nil && len(groupBookings) > 0 {
			return s.boardGroupBookings(ctx, existing.ID, groupBookings, staffID, callerCompanyID, role)
		}
	}

	b, err := s.repo.BoardPassenger(ctx, bookingID, staffID)
	if err != nil {
		if errors.Is(err, domain.ErrBookingTransitionFailed) {
			latest, getErr := s.repo.GetBooking(ctx, bookingID)
			if getErr != nil {
				return nil, getErr
			}
			return nil, fmt.Errorf("%w: %s", domain.ErrBookingNotBoardable, latest.Status)
		}
		return nil, err
	}
	b.BoardedBookings = []*domain.Booking{b}
	return b, nil
}

func (s *bookingService) boardGroupBookings(ctx context.Context, primaryID string, group []*domain.Booking, staffID, callerCompanyID, role string) (*domain.Booking, error) {
	if role == "ROLE_STAFF" || role == "ROLE_BUS_WORKER_ADMIN" {
		for _, item := range group {
			if callerCompanyID == "" || item.CompanyID == "" || item.CompanyID != callerCompanyID {
				return nil, domain.ErrForbidden
			}
		}
	}

	sort.Slice(group, func(i, j int) bool {
		return group[i].SeatNumber < group[j].SeatNumber
	})

	var primary *domain.Booking
	boarded := make([]*domain.Booking, 0, len(group))
	newlyBoardedCount := 0
	var nonBoardableStatus string

	for _, item := range group {
		switch item.Status {
		case "CONFIRMED":
			b, err := s.repo.BoardPassenger(ctx, item.ID, staffID)
			if err != nil {
				if errors.Is(err, domain.ErrBookingTransitionFailed) {
					latest, getErr := s.repo.GetBooking(ctx, item.ID)
					if getErr != nil {
						return nil, getErr
					}
					if latest.Status == "BOARDED" {
						boarded = append(boarded, latest)
						if item.ID == primaryID || primary == nil {
							primary = latest
						}
						continue
					}
					return nil, fmt.Errorf("%w: %s", domain.ErrBookingNotBoardable, latest.Status)
				}
				return nil, err
			}
			newlyBoardedCount++
			boarded = append(boarded, b)
			if item.ID == primaryID || primary == nil {
				primary = b
			}
		case "BOARDED":
			boarded = append(boarded, item)
			if item.ID == primaryID || primary == nil {
				primary = item
			}
		default:
			if nonBoardableStatus == "" {
				nonBoardableStatus = item.Status
			}
		}
	}

	if newlyBoardedCount == 0 {
		status := nonBoardableStatus
		if status == "" && len(group) > 0 {
			status = group[0].Status
		}
		return nil, fmt.Errorf("%w: %s", domain.ErrBookingNotBoardable, status)
	}

	if primary == nil {
		primary = boarded[0]
	}
	primaryCopy := *primary
	primaryCopy.BoardedBookings = boarded
	return &primaryCopy, nil
}

func (s *bookingService) ProxyBooking(ctx context.Context, scheduleID, companyID, seatNumber, passengerName, passengerPhone, staffID string, price float64, role string) (*domain.Booking, error) {
	// 1. Price Integrity & Ownership: Fetch real schedule from Fleet Service
	sched, err := s.fleetClient.GetSchedule(ctx, &fleetpb.GetScheduleRequest{Id: scheduleID})
	if err != nil {
		return nil, fmt.Errorf("failed to verify schedule price: %w", err)
	}

	if role == "ROLE_STAFF" || role == "ROLE_BUS_WORKER_ADMIN" {
		if companyID == "" || sched.CompanyId == "" || sched.CompanyId != companyID {
			return nil, domain.ErrForbidden
		}
	}
	if sched.CompanyId != "" {
		companyID = sched.CompanyId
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

	// Cancelling a PENDING group reservation releases all seats in the group and cancels its PaymentIntent.
	if existing.Status == "PENDING" && existing.GroupID != "" {
		groupBookings, grpErr := s.repo.GetBookingsByGroupID(ctx, existing.GroupID)
		if grpErr == nil && len(groupBookings) > 0 {
			var primaryCancelled *domain.Booking
			for _, item := range groupBookings {
				if item.Status != "PENDING" {
					continue
				}
				c, cErr := s.repo.CancelBooking(ctx, item.ID)
				if cErr != nil {
					if errors.Is(cErr, domain.ErrBookingTransitionFailed) {
						continue
					}
					return nil, cErr
				}
				lockKey := fmt.Sprintf("seat_lock:%s:%s", item.ScheduleID, item.SeatNumber)
				_ = s.redisLock.ReleaseLock(ctx, lockKey)
				s.notifyBookingCancelled(ctx, c)
				if item.ID == bookingID || primaryCancelled == nil {
					primaryCancelled = c
				}
			}
			if primaryCancelled != nil {
				s.cancelPaymentIntentBestEffort(ctx, existing.GroupID)
				return primaryCancelled, nil
			}
		}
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

	if existing.Status == "PENDING" {
		intentRef := existing.ID
		if existing.GroupID != "" {
			intentRef = existing.GroupID
		}
		s.cancelPaymentIntentBestEffort(ctx, intentRef)
	}

	s.notifyBookingCancelled(ctx, cancelled)
	return cancelled, nil
}

func (s *bookingService) cancelPaymentIntentBestEffort(ctx context.Context, bookingOrGroupID string) {
	if s.paymentClient == nil || bookingOrGroupID == "" {
		return
	}
	payCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, _ = s.paymentClient.CancelPaymentIntent(payCtx, &pb.CancelPaymentIntentRequest{
		BookingId: bookingOrGroupID,
	})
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
			intentRef := b.ID
			if b.GroupID != "" {
				intentRef = b.GroupID
			}
			payCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			_, _ = s.paymentClient.CancelPaymentIntent(payCtx, &pb.CancelPaymentIntentRequest{
				BookingId: intentRef,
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

func (s *bookingService) GetBoardingManifest(ctx context.Context, scheduleID, callerCompanyID, role string) ([]*domain.Booking, error) {
	if role == "ROLE_STAFF" || role == "ROLE_BUS_WORKER_ADMIN" {
		sched, err := s.fleetClient.GetSchedule(ctx, &fleetpb.GetScheduleRequest{Id: scheduleID})
		if err != nil {
			return nil, fmt.Errorf("failed to verify schedule ownership: %w", err)
		}
		if callerCompanyID == "" || sched.CompanyId == "" || sched.CompanyId != callerCompanyID {
			return nil, domain.ErrForbidden
		}
	}
	return s.repo.GetBoardingManifest(ctx, scheduleID)
}

func (s *bookingService) ListTakenSeats(ctx context.Context, scheduleID string) ([]string, error) {
	return s.repo.ListTakenSeats(ctx, scheduleID)
}

func (s *bookingService) GetMetrics(ctx context.Context, companyID string) (*domain.BookingMetrics, error) {
	return s.repo.GetMetrics(ctx, companyID)
}
