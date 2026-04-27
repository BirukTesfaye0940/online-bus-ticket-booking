package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/biruk/bus-ticket/booking-service/internal/domain"
	"github.com/biruk/bus-ticket/booking-service/internal/repository"
	paymentpb "github.com/biruk/bus-ticket/booking-service/proto"
)

type bookingService struct {
	repo          domain.BookingRepository
	redisLock     repository.RedisLock
	paymentClient paymentpb.PaymentServiceClient
}

func NewBookingService(repo domain.BookingRepository, rLock repository.RedisLock, pc paymentpb.PaymentServiceClient) domain.BookingService {
	return &bookingService{
		repo:          repo,
		redisLock:     rLock,
		paymentClient: pc,
	}
}

func (s *bookingService) InitiateBooking(ctx context.Context, userID, scheduleID, seatNumber string, price float64) (*domain.Booking, string, error) {
	lockKey := fmt.Sprintf("seat_lock:%s:%s", scheduleID, seatNumber)

	// 1. Acquire Redis Lock (10 minute hold)
	locked, err := s.redisLock.AcquireLock(ctx, lockKey, 10*time.Minute)
	if err != nil {
		return nil, "", fmt.Errorf("system error acquiring lock: %w", err)
	}
	if !locked {
		return nil, "", fmt.Errorf("seat already locked or taken by another user")
	}

	// 2. Insert PENDING booking to Postgres safely (No passenger name for self-service init)
	booking, err := s.repo.CreateBooking(ctx, userID, scheduleID, seatNumber, "PENDING", price, "", "", "")
	if err != nil {
		_ = s.redisLock.ReleaseLock(ctx, lockKey)
		return nil, "", fmt.Errorf("failed to record pending database entry: %w", err)
	}

	// 3. Initiate PaymentIntent Generation via Payment Service
	payReq := &paymentpb.CreatePaymentIntentRequest{
		UserId:    userID,
		BookingId: booking.ID,
		Amount:    price,
	}

	payRes, err := s.paymentClient.CreatePaymentIntent(ctx, payReq)
	if err != nil {
		s.repo.UpdateBookingStatus(context.Background(), booking.ID, "FAILED")
		_ = s.redisLock.ReleaseLock(context.Background(), lockKey)
		return nil, "", fmt.Errorf("payment intent failed upstream: %v", err)
	}

	return booking, payRes.ClientSecret, nil
}

func (s *bookingService) ConfirmBooking(ctx context.Context, bookingID, userID string) (*domain.Booking, error) {
	return s.repo.UpdateBookingStatus(ctx, bookingID, "CONFIRMED")
}

func (s *bookingService) BoardPassenger(ctx context.Context, bookingID, staffID string) (*domain.Booking, error) {
	// 1. Verify booking is CONFIRMED before boarding
	// (In a real system, we'd fetch first, but repo.BoardPassenger handles the update)
	return s.repo.BoardPassenger(ctx, bookingID, staffID)
}

func (s *bookingService) ProxyBooking(ctx context.Context, scheduleID, seatNumber, passengerName, passengerPhone, staffID string, price float64) (*domain.Booking, error) {
	lockKey := fmt.Sprintf("seat_lock:%s:%s", scheduleID, seatNumber)

	// 1. Staff bookings still require locks to prevent race conditions
	locked, err := s.redisLock.AcquireLock(ctx, lockKey, 10*time.Minute)
	if err != nil {
		return nil, fmt.Errorf("lock error: %w", err)
	}
	if !locked {
		return nil, errors.New("seat already taken")
	}

	// 2. Create booking as 'CONFIRMED' directly (assuming cash collected)
	booking, err := s.repo.CreateBooking(ctx, "", scheduleID, seatNumber, "CONFIRMED", price, passengerName, passengerPhone, staffID)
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
