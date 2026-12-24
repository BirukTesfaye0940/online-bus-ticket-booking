package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/biruk/bus-ticket/booking-service/internal/domain"
	fleetpb "github.com/biruk/bus-ticket/booking-service/internal/proto/fleet"
	pb "github.com/biruk/bus-ticket/booking-service/proto"
	"google.golang.org/grpc"
)

type fakeBookingRepo struct {
	createFn       func(ctx context.Context, userID, scheduleID, companyID, seatNumber, status string, price float64, passengerName, passengerPhone, proxyBookedBy string) (*domain.Booking, error)
	getFn          func(ctx context.Context, bookingID string) (*domain.Booking, error)
	updateStatusFn func(ctx context.Context, bookingID string, status string) (*domain.Booking, error)
}

func (f *fakeBookingRepo) CreateBooking(ctx context.Context, userID, scheduleID, companyID, seatNumber, status string, price float64, passengerName, passengerPhone, proxyBookedBy string) (*domain.Booking, error) {
	if f.createFn != nil {
		return f.createFn(ctx, userID, scheduleID, companyID, seatNumber, status, price, passengerName, passengerPhone, proxyBookedBy)
	}
	return &domain.Booking{
		ID:         "booking-1",
		UserID:     userID,
		ScheduleID: scheduleID,
		CompanyID:  companyID,
		SeatNumber: seatNumber,
		Status:     status,
		Price:      price,
	}, nil
}

func (f *fakeBookingRepo) GetBooking(ctx context.Context, bookingID string) (*domain.Booking, error) {
	if f.getFn != nil {
		return f.getFn(ctx, bookingID)
	}
	return &domain.Booking{ID: bookingID, Status: "CONFIRMED"}, nil
}

func (f *fakeBookingRepo) UpdateBookingStatus(ctx context.Context, bookingID string, status string) (*domain.Booking, error) {
	if f.updateStatusFn != nil {
		return f.updateStatusFn(ctx, bookingID, status)
	}
	return &domain.Booking{ID: bookingID, Status: status}, nil
}

func (f *fakeBookingRepo) BoardPassenger(ctx context.Context, bookingID, staffID string) (*domain.Booking, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeBookingRepo) ListUserBookings(ctx context.Context, userID string, limit, offset int32) ([]*domain.Booking, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeBookingRepo) GetBoardingManifest(ctx context.Context, scheduleID string) ([]*domain.Booking, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeBookingRepo) GetMetrics(ctx context.Context, companyID string) (*domain.BookingMetrics, error) {
	return nil, errors.New("not implemented")
}

type fakeRedisLock struct {
	acquireCalled bool
	releaseCalled bool
	acquireResult bool
	acquireErr    error
}

func (f *fakeRedisLock) AcquireLock(ctx context.Context, key string, expiration time.Duration) (bool, error) {
	f.acquireCalled = true
	return f.acquireResult, f.acquireErr
}

func (f *fakeRedisLock) ReleaseLock(ctx context.Context, key string) error {
	f.releaseCalled = true
	return nil
}

type fakePaymentClient struct {
	pb.PaymentServiceClient
	lastReq *pb.CreatePaymentIntentRequest
	secret  string
	err     error
}

func (f *fakePaymentClient) CreatePaymentIntent(ctx context.Context, in *pb.CreatePaymentIntentRequest, opts ...grpc.CallOption) (*pb.CreatePaymentIntentResponse, error) {
	f.lastReq = in
	if f.err != nil {
		return nil, f.err
	}
	return &pb.CreatePaymentIntentResponse{ClientSecret: f.secret}, nil
}

type fakeFleetClient struct {
	fleetpb.FleetServiceClient
	sched *fleetpb.ScheduleResponse
	err   error
}

func (f *fakeFleetClient) GetSchedule(ctx context.Context, in *fleetpb.GetScheduleRequest, opts ...grpc.CallOption) (*fleetpb.ScheduleResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.sched, nil
}

func TestInitiateBooking_UsesOfficialFleetPriceWhenOmitted(t *testing.T) {
	var createdPrice float64
	repo := &fakeBookingRepo{
		createFn: func(ctx context.Context, userID, scheduleID, companyID, seatNumber, status string, price float64, passengerName, passengerPhone, proxyBookedBy string) (*domain.Booking, error) {
			createdPrice = price
			return &domain.Booking{ID: "b-1", UserID: userID, ScheduleID: scheduleID, SeatNumber: seatNumber, Status: status, Price: price}, nil
		},
	}
	lock := &fakeRedisLock{acquireResult: true}
	pay := &fakePaymentClient{secret: "cs_test_123"}
	fleet := &fakeFleetClient{sched: &fleetpb.ScheduleResponse{Id: "sched-1", Price: 1200.50}}

	svc := NewBookingService(repo, lock, pay, fleet)
	b, secret, err := svc.InitiateBooking(context.Background(), "user-1", "sched-1", "comp-1", "A1", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if secret != "cs_test_123" {
		t.Fatalf("expected client secret cs_test_123, got %q", secret)
	}
	if createdPrice != 1200.50 || b.Price != 1200.50 {
		t.Fatalf("expected stored price 1200.50, got %.2f", createdPrice)
	}
	if pay.lastReq == nil || pay.lastReq.Amount != 1200.50 {
		t.Fatalf("expected payment intent amount 1200.50, got %+v", pay.lastReq)
	}
}

func TestInitiateBooking_RejectsTamperedPriceBeforeLocking(t *testing.T) {
	repo := &fakeBookingRepo{
		createFn: func(ctx context.Context, userID, scheduleID, companyID, seatNumber, status string, price float64, passengerName, passengerPhone, proxyBookedBy string) (*domain.Booking, error) {
			t.Fatal("CreateBooking should not be called on price mismatch")
			return nil, nil
		},
	}
	lock := &fakeRedisLock{acquireResult: true}
	pay := &fakePaymentClient{secret: "cs_test_123"}
	fleet := &fakeFleetClient{sched: &fleetpb.ScheduleResponse{Id: "sched-1", Price: 1200}}

	svc := NewBookingService(repo, lock, pay, fleet)
	_, _, err := svc.InitiateBooking(context.Background(), "user-1", "sched-1", "comp-1", "A1", 10)
	if err == nil {
		t.Fatal("expected price mismatch error, got nil")
	}
	if lock.acquireCalled {
		t.Fatal("expected redis lock not to be acquired on price mismatch")
	}
	if pay.lastReq != nil {
		t.Fatal("expected payment intent not to be created on price mismatch")
	}
}

func TestInitiateBooking_FailsWhenFleetLookupFails(t *testing.T) {
	lock := &fakeRedisLock{acquireResult: true}
	svc := NewBookingService(&fakeBookingRepo{}, lock, &fakePaymentClient{}, &fakeFleetClient{err: errors.New("fleet unavailable")})

	_, _, err := svc.InitiateBooking(context.Background(), "user-1", "sched-1", "comp-1", "A1", 500)
	if err == nil {
		t.Fatal("expected error when fleet lookup fails")
	}
	if lock.acquireCalled {
		t.Fatal("expected redis lock not to be acquired when fleet lookup fails")
	}
}

func TestInitiateBooking_ReleasesLockAndMarksFailedWhenPaymentFails(t *testing.T) {
	var updatedStatus string
	repo := &fakeBookingRepo{
		updateStatusFn: func(ctx context.Context, bookingID, status string) (*domain.Booking, error) {
			updatedStatus = status
			return &domain.Booking{ID: bookingID, Status: status}, nil
		},
	}
	lock := &fakeRedisLock{acquireResult: true}
	pay := &fakePaymentClient{err: errors.New("stripe down")}
	fleet := &fakeFleetClient{sched: &fleetpb.ScheduleResponse{Id: "sched-1", Price: 800}}

	svc := NewBookingService(repo, lock, pay, fleet)
	_, _, err := svc.InitiateBooking(context.Background(), "user-1", "sched-1", "comp-1", "A1", 800)
	if err == nil {
		t.Fatal("expected error when payment intent fails")
	}
	if updatedStatus != "FAILED" {
		t.Fatalf("expected booking status FAILED, got %q", updatedStatus)
	}
	if !lock.releaseCalled {
		t.Fatal("expected redis lock to be released when payment intent fails")
	}
}

func TestProxyBooking_UsesEmptyUserIDAndOfficialPrice(t *testing.T) {
	var capturedUserID, capturedStatus, capturedPhone string
	var capturedPrice float64
	repo := &fakeBookingRepo{
		createFn: func(ctx context.Context, userID, scheduleID, companyID, seatNumber, status string, price float64, passengerName, passengerPhone, proxyBookedBy string) (*domain.Booking, error) {
			capturedUserID = userID
			capturedStatus = status
			capturedPhone = passengerPhone
			capturedPrice = price
			return &domain.Booking{ID: "b-proxy", UserID: userID, Status: status, Price: price, PassengerName: passengerName, PassengerPhone: passengerPhone}, nil
		},
	}
	lock := &fakeRedisLock{acquireResult: true}
	fleet := &fakeFleetClient{sched: &fleetpb.ScheduleResponse{Id: "sched-1", Price: 950}}

	svc := NewBookingService(repo, lock, &fakePaymentClient{}, fleet)
	b, err := svc.ProxyBooking(context.Background(), "sched-1", "comp-1", "B2", "Abebe", "+251911000000", "staff-1", 950)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedUserID != "" || b.UserID != "" {
		t.Fatalf("expected empty user_id for proxy booking, got %q", capturedUserID)
	}
	if capturedStatus != "CONFIRMED" || capturedPrice != 950 || capturedPhone != "+251911000000" {
		t.Fatalf("unexpected proxy booking fields: status=%q price=%.2f phone=%q", capturedStatus, capturedPrice, capturedPhone)
	}
}

func TestGetBooking_ReturnsBookingFromRepo(t *testing.T) {
	repo := &fakeBookingRepo{
		getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return &domain.Booking{ID: bookingID, Status: "CONFIRMED", CompanyID: "comp-1"}, nil
		},
	}
	svc := NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{})

	b, err := svc.GetBooking(context.Background(), "booking-42")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b.ID != "booking-42" || b.CompanyID != "comp-1" || b.Status != "CONFIRMED" {
		t.Fatalf("unexpected booking: %+v", b)
	}
}
