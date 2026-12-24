package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/biruk/bus-ticket/booking-service/internal/domain"
	"github.com/biruk/bus-ticket/booking-service/internal/repository"
	pb "github.com/biruk/bus-ticket/booking-service/proto"
	fleetpb "github.com/biruk/bus-ticket/booking-service/internal/proto/fleet"
)

type bookingService struct {
	repo          domain.BookingRepository
	redisLock     repository.RedisLock
	paymentClient pb.PaymentServiceClient
	fleetClient   fleetpb.FleetServiceClient
}

func NewBookingService(repo domain.BookingRepository, rLock repository.RedisLock, pc pb.PaymentServiceClient, fc fleetpb.FleetServiceClient) domain.BookingService {
	return &bookingService{
		repo:          repo,
		redisLock:     rLock,
		paymentClient: pc,
		fleetClient:   fc,
	}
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
	return s.repo.UpdateBookingStatus(ctx, bookingID, "CONFIRMED")
}

func (s *bookingService) BoardPassenger(ctx context.Context, bookingID, staffID string) (*domain.Booking, error) {
	// 1. Fetch booking to verify company cross-tenant security
	// In a real system, we might have a GetBooking repo method.
	// We'll proceed with the assumption that staff_id context provides company_id which we should validate.
	// For now, repo.BoardPassenger implements the status update.
	return s.repo.BoardPassenger(ctx, bookingID, staffID)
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

	return booking, nil
}

func (s *bookingService) CancelBooking(ctx context.Context, bookingID, userID string) (*domain.Booking, error) {
	return s.repo.UpdateBookingStatus(ctx, bookingID, "CANCELLED")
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
