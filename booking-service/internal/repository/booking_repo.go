package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/biruk/bus-ticket/booking-service/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type bookingRepository struct {
	queries *Queries
}

func NewBookingRepository(q *Queries) domain.BookingRepository {
	return &bookingRepository{queries: q}
}

func (r *bookingRepository) CreateBooking(ctx context.Context, userID, scheduleID, companyID, seatNumber, status string, price float64, passengerName, passengerPhone, proxyBookedBy string) (*domain.Booking, error) {
	return r.CreateBookingWithGroup(ctx, userID, scheduleID, companyID, seatNumber, status, price, passengerName, passengerPhone, proxyBookedBy, "")
}

func (r *bookingRepository) CreateBookingWithGroup(ctx context.Context, userID, scheduleID, companyID, seatNumber, status string, price float64, passengerName, passengerPhone, proxyBookedBy, groupID string) (*domain.Booking, error) {
	numericPrice := pgtype.Numeric{}
	_ = numericPrice.Scan(fmt.Sprintf("%f", price))

	b, err := r.queries.CreateBooking(ctx, CreateBookingParams{
		UserID:         r.stringToUUID(userID),
		ScheduleID:     r.stringToUUID(scheduleID),
		CompanyID:      r.stringToUUID(companyID),
		SeatNumber:     seatNumber,
		Status:         status,
		Price:          numericPrice,
		PassengerName:  pgtype.Text{String: passengerName, Valid: passengerName != ""},
		PassengerPhone: pgtype.Text{String: passengerPhone, Valid: passengerPhone != ""},
		ProxyBookedBy:  r.stringToUUID(proxyBookedBy),
		GroupID:        r.stringToUUID(groupID),
	})
	if err != nil {
		return nil, err
	}

	return r.toDomainBooking(b), nil
}

func (r *bookingRepository) GetBookingsByGroupID(ctx context.Context, groupID string) ([]*domain.Booking, error) {
	rows, err := r.queries.GetBookingsByGroupID(ctx, r.stringToUUID(groupID))
	if err != nil {
		return nil, err
	}
	res := make([]*domain.Booking, len(rows))
	for i, b := range rows {
		res[i] = r.toDomainBooking(b)
	}
	return res, nil
}

func (r *bookingRepository) GetBooking(ctx context.Context, bookingID string) (*domain.Booking, error) {
	b, err := r.queries.GetBooking(ctx, r.stringToUUID(bookingID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrBookingNotFound
		}
		return nil, err
	}

	return r.toDomainBooking(b), nil
}

func (r *bookingRepository) ConfirmBooking(ctx context.Context, bookingID string) (*domain.Booking, error) {
	b, err := r.queries.ConfirmBooking(ctx, r.stringToUUID(bookingID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrBookingTransitionFailed
		}
		return nil, err
	}

	return r.toDomainBooking(b), nil
}

func (r *bookingRepository) CancelBooking(ctx context.Context, bookingID string) (*domain.Booking, error) {
	b, err := r.queries.CancelBooking(ctx, r.stringToUUID(bookingID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrBookingTransitionFailed
		}
		return nil, err
	}

	return r.toDomainBooking(b), nil
}

func (r *bookingRepository) ExpireStalePendingBookings(ctx context.Context, olderThan time.Duration) ([]*domain.Booking, error) {
	seconds := int64(olderThan.Seconds())
	rows, err := r.queries.ExpireStalePendingBookings(ctx, seconds)
	if err != nil {
		return nil, err
	}

	res := make([]*domain.Booking, len(rows))
	for i, b := range rows {
		res[i] = r.toDomainBooking(b)
	}
	return res, nil
}

func (r *bookingRepository) UpdateBookingStatus(ctx context.Context, bookingID string, status string) (*domain.Booking, error) {
	b, err := r.queries.UpdateBookingStatus(ctx, UpdateBookingStatusParams{
		ID:     r.stringToUUID(bookingID),
		Status: status,
	})
	if err != nil {
		return nil, err
	}

	return r.toDomainBooking(b), nil
}

func (r *bookingRepository) BoardPassenger(ctx context.Context, bookingID, staffID string) (*domain.Booking, error) {
	b, err := r.queries.BoardPassenger(ctx, BoardPassengerParams{
		ID:        r.stringToUUID(bookingID),
		BoardedBy: r.stringToUUID(staffID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrBookingTransitionFailed
		}
		return nil, err
	}

	return r.toDomainBooking(b), nil
}

func (r *bookingRepository) ListUserBookings(ctx context.Context, userID string, limit, offset int32) ([]*domain.Booking, error) {
	bookings, err := r.queries.ListUserBookings(ctx, ListUserBookingsParams{
		UserID: r.stringToUUID(userID),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, err
	}

	res := make([]*domain.Booking, len(bookings))
	for i, b := range bookings {
		res[i] = r.toDomainBooking(b)
	}

	return res, nil
}

func (r *bookingRepository) GetBoardingManifest(ctx context.Context, scheduleID string) ([]*domain.Booking, error) {
	bookings, err := r.queries.GetBoardingManifest(ctx, r.stringToUUID(scheduleID))
	if err != nil {
		return nil, err
	}

	res := make([]*domain.Booking, len(bookings))
	for i, b := range bookings {
		res[i] = r.toDomainBooking(b)
	}

	return res, nil
}

func (r *bookingRepository) GetMetrics(ctx context.Context, companyID string) (*domain.BookingMetrics, error) {
	if companyID != "" {
		m, err := r.queries.GetCompanyMetrics(ctx, r.stringToUUID(companyID))
		if err != nil {
			return nil, err
		}
		
		rev, _ := m.TotalRevenue.Float64Value()
		return &domain.BookingMetrics{
			TotalRevenue:      rev.Float64,
			TotalBookings:     m.TotalBookings,
			ConfirmedBookings: m.ConfirmedBookings,
			BoardedPassengers: m.BoardedPassengers,
		}, nil
	}

	m, err := r.queries.GetGlobalMetrics(ctx)
	if err != nil {
		return nil, err
	}

	rev, _ := m.TotalRevenue.Float64Value()
	return &domain.BookingMetrics{
		TotalRevenue:      rev.Float64,
		TotalBookings:     m.TotalBookings,
		ConfirmedBookings: m.ConfirmedBookings,
		BoardedPassengers: m.BoardedPassengers,
	}, nil
}

func (r *bookingRepository) ListTakenSeats(ctx context.Context, scheduleID string) ([]string, error) {
	return r.queries.ListTakenSeats(ctx, r.stringToUUID(scheduleID))
}

func (r *bookingRepository) toDomainBooking(b Booking) *domain.Booking {
	p, _ := b.Price.Float64Value()
	return &domain.Booking{
		ID:             r.uuidToString(b.ID),
		UserID:         r.uuidToString(b.UserID),
		ScheduleID:     r.uuidToString(b.ScheduleID),
		CompanyID:      r.uuidToString(b.CompanyID),
		GroupID:        r.uuidToString(b.GroupID),
		SeatNumber:     b.SeatNumber,
		Status:         b.Status,
		Price:          p.Float64,
		PassengerName:  b.PassengerName.String,
		PassengerPhone: b.PassengerPhone.String,
		ProxyBookedBy:  r.uuidToString(b.ProxyBookedBy),
		BoardedAt:      b.BoardedAt.Time,
		BoardedBy:      r.uuidToString(b.BoardedBy),
		CreatedAt:      b.CreatedAt.Time,
		UpdatedAt:      b.UpdatedAt.Time,
	}
}

func (r *bookingRepository) uuidToString(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return uuid.UUID(id.Bytes).String()
}

func (r *bookingRepository) stringToUUID(str string) pgtype.UUID {
	u, err := uuid.Parse(str)
	if err != nil {
		return pgtype.UUID{Valid: false}
	}
	return pgtype.UUID{Bytes: u, Valid: true}
}
