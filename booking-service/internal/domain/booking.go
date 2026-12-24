package domain

import (
	"context"
	"errors"
	"time"
)

var (
	ErrBookingTransitionFailed = errors.New("booking status transition not allowed")
	ErrBookingNotConfirmable   = errors.New("booking cannot be confirmed")
	ErrBookingNotCancellable   = errors.New("booking cannot be cancelled")
	ErrBookingNotBoardable     = errors.New("booking cannot be boarded")
	ErrBookingNotFound         = errors.New("booking not found")
	ErrForbidden               = errors.New("forbidden")
)

type Booking struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	ScheduleID     string    `json:"schedule_id"`
	CompanyID      string    `json:"company_id"`
	SeatNumber     string    `json:"seat_number"`
	Status         string    `json:"status"` // PENDING, CONFIRMED, BOARDED, CANCELLED, EXPIRED, FAILED
	Price          float64   `json:"price"`
	PassengerName  string    `json:"passenger_name"`
	PassengerPhone string    `json:"passenger_phone"`
	ProxyBookedBy  string    `json:"proxy_booked_by"`
	BoardedAt      time.Time `json:"boarded_at"`
	BoardedBy      string    `json:"boarded_by"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type BookingMetrics struct {
	TotalRevenue      float64 `json:"total_revenue"`
	TotalBookings     int32   `json:"total_bookings"`
	ConfirmedBookings int32   `json:"confirmed_bookings"`
	BoardedPassengers int32   `json:"boarded_passengers"`
}

type BookingRepository interface {
	CreateBooking(ctx context.Context, userID, scheduleID, companyID, seatNumber, status string, price float64, passengerName, passengerPhone, proxyBookedBy string) (*Booking, error)
	GetBooking(ctx context.Context, bookingID string) (*Booking, error)
	UpdateBookingStatus(ctx context.Context, bookingID string, status string) (*Booking, error)
	ConfirmBooking(ctx context.Context, bookingID string) (*Booking, error)
	CancelBooking(ctx context.Context, bookingID string) (*Booking, error)
	ExpireStalePendingBookings(ctx context.Context, olderThan time.Duration) ([]*Booking, error)
	BoardPassenger(ctx context.Context, bookingID, staffID string) (*Booking, error)
	ListUserBookings(ctx context.Context, userID string, limit, offset int32) ([]*Booking, error)
	GetBoardingManifest(ctx context.Context, scheduleID string) ([]*Booking, error)
	GetMetrics(ctx context.Context, companyID string) (*BookingMetrics, error)
}

type BookingService interface {
	InitiateBooking(ctx context.Context, userID, scheduleID, companyID, seatNumber string, price float64) (*Booking, string, error)
	GetBooking(ctx context.Context, bookingID string) (*Booking, error)
	ConfirmBooking(ctx context.Context, bookingID, userID string) (*Booking, error)
	BoardPassenger(ctx context.Context, bookingID, staffID string) (*Booking, error)
	ProxyBooking(ctx context.Context, scheduleID, companyID, seatNumber, passengerName, passengerPhone, staffID string, price float64) (*Booking, error)
	CancelBooking(ctx context.Context, bookingID, userID, role, companyID string) (*Booking, error)
	ExpireStalePendingBookings(ctx context.Context, olderThan time.Duration) (int, error)
	ListUserBookings(ctx context.Context, userID string, limit, offset int32) ([]*Booking, error)
	GetBoardingManifest(ctx context.Context, scheduleID string) ([]*Booking, error)
	GetMetrics(ctx context.Context, companyID string) (*BookingMetrics, error)
}
