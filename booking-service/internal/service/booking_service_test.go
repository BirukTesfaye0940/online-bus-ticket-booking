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
	createGroupFn  func(ctx context.Context, userID, scheduleID, companyID, seatNumber, status string, price float64, passengerName, passengerPhone, proxyBookedBy, groupID string) (*domain.Booking, error)
	getFn          func(ctx context.Context, bookingID string) (*domain.Booking, error)
	getGroupFn     func(ctx context.Context, groupID string) ([]*domain.Booking, error)
	updateStatusFn func(ctx context.Context, bookingID string, status string) (*domain.Booking, error)
	confirmFn      func(ctx context.Context, bookingID string) (*domain.Booking, error)
	cancelFn       func(ctx context.Context, bookingID string) (*domain.Booking, error)
	expireFn       func(ctx context.Context, olderThan time.Duration) ([]*domain.Booking, error)
	boardFn        func(ctx context.Context, bookingID, staffID string) (*domain.Booking, error)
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

func (f *fakeBookingRepo) CreateBookingWithGroup(ctx context.Context, userID, scheduleID, companyID, seatNumber, status string, price float64, passengerName, passengerPhone, proxyBookedBy, groupID string) (*domain.Booking, error) {
	if f.createGroupFn != nil {
		return f.createGroupFn(ctx, userID, scheduleID, companyID, seatNumber, status, price, passengerName, passengerPhone, proxyBookedBy, groupID)
	}
	b, err := f.CreateBooking(ctx, userID, scheduleID, companyID, seatNumber, status, price, passengerName, passengerPhone, proxyBookedBy)
	if b != nil {
		b.GroupID = groupID
	}
	return b, err
}

func (f *fakeBookingRepo) GetBookingsByGroupID(ctx context.Context, groupID string) ([]*domain.Booking, error) {
	if f.getGroupFn != nil {
		return f.getGroupFn(ctx, groupID)
	}
	return nil, nil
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

func (f *fakeBookingRepo) ConfirmBooking(ctx context.Context, bookingID string) (*domain.Booking, error) {
	if f.confirmFn != nil {
		return f.confirmFn(ctx, bookingID)
	}
	return &domain.Booking{ID: bookingID, Status: "CONFIRMED"}, nil
}

func (f *fakeBookingRepo) CancelBooking(ctx context.Context, bookingID string) (*domain.Booking, error) {
	if f.cancelFn != nil {
		return f.cancelFn(ctx, bookingID)
	}
	return &domain.Booking{ID: bookingID, Status: "CANCELLED"}, nil
}

func (f *fakeBookingRepo) ExpireStalePendingBookings(ctx context.Context, olderThan time.Duration) ([]*domain.Booking, error) {
	if f.expireFn != nil {
		return f.expireFn(ctx, olderThan)
	}
	return nil, nil
}

func (f *fakeBookingRepo) BoardPassenger(ctx context.Context, bookingID, staffID string) (*domain.Booking, error) {
	if f.boardFn != nil {
		return f.boardFn(ctx, bookingID, staffID)
	}
	return nil, errors.New("not implemented")
}

func (f *fakeBookingRepo) ListUserBookings(ctx context.Context, userID string, limit, offset int32) ([]*domain.Booking, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeBookingRepo) GetBoardingManifest(ctx context.Context, scheduleID string) ([]*domain.Booking, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeBookingRepo) ListTakenSeats(ctx context.Context, scheduleID string) ([]string, error) {
	return nil, nil
}

func (f *fakeBookingRepo) GetMetrics(ctx context.Context, companyID string) (*domain.BookingMetrics, error) {
	return nil, errors.New("not implemented")
}

type fakeRedisLock struct {
	acquireCalled bool
	releaseCalled bool
	releasedKeys  []string
	acquireResult bool
	acquireErr    error
}

func (f *fakeRedisLock) AcquireLock(ctx context.Context, key string, expiration time.Duration) (bool, error) {
	f.acquireCalled = true
	return f.acquireResult, f.acquireErr
}

func (f *fakeRedisLock) ReleaseLock(ctx context.Context, key string) error {
	f.releaseCalled = true
	f.releasedKeys = append(f.releasedKeys, key)
	return nil
}

type fakePaymentClient struct {
	pb.PaymentServiceClient
	lastReq           *pb.CreatePaymentIntentRequest
	cancelledBookings []string
	cancelErrByID     map[string]error
	secret            string
	err               error
}

func (f *fakePaymentClient) CreatePaymentIntent(ctx context.Context, in *pb.CreatePaymentIntentRequest, opts ...grpc.CallOption) (*pb.CreatePaymentIntentResponse, error) {
	f.lastReq = in
	if f.err != nil {
		return nil, f.err
	}
	return &pb.CreatePaymentIntentResponse{ClientSecret: f.secret}, nil
}

func (f *fakePaymentClient) CancelPaymentIntent(ctx context.Context, in *pb.CancelPaymentIntentRequest, opts ...grpc.CallOption) (*pb.CancelPaymentIntentResponse, error) {
	f.cancelledBookings = append(f.cancelledBookings, in.BookingId)
	if err, ok := f.cancelErrByID[in.BookingId]; ok {
		return nil, err
	}
	return &pb.CancelPaymentIntentResponse{Cancelled: true, Status: "CANCELLED"}, nil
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
	fleet := &fakeFleetClient{sched: &fleetpb.ScheduleResponse{Id: "sched-1", Price: 950, CompanyId: "comp-1"}}

	svc := NewBookingService(repo, lock, &fakePaymentClient{}, fleet)
	b, err := svc.ProxyBooking(context.Background(), "sched-1", "comp-1", "B2", "Abebe", "+251911000000", "staff-1", 950, "ROLE_STAFF")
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

func TestConfirmBooking_IdempotentAndGuardsStatuses(t *testing.T) {
	cases := []struct {
		name           string
		existingStatus string
		wantStatus     string
		wantErr        error
	}{
		{name: "already confirmed is idempotent", existingStatus: "CONFIRMED", wantStatus: "CONFIRMED"},
		{name: "boarded is never downgraded", existingStatus: "BOARDED", wantStatus: "BOARDED"},
		{name: "expired cannot be confirmed", existingStatus: "EXPIRED", wantErr: domain.ErrBookingNotConfirmable},
		{name: "cancelled cannot be confirmed", existingStatus: "CANCELLED", wantErr: domain.ErrBookingNotConfirmable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeBookingRepo{
				confirmFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
					return nil, domain.ErrBookingTransitionFailed
				},
				getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
					return &domain.Booking{ID: bookingID, Status: tc.existingStatus}, nil
				},
			}
			svc := NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{})
			b, err := svc.ConfirmBooking(context.Background(), "b-1", "u-1")
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected error %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if b.Status != tc.wantStatus {
				t.Fatalf("expected status %q, got %q", tc.wantStatus, b.Status)
			}
		})
	}
}

func TestCancelBooking_OwnershipAndStatusChecks(t *testing.T) {
	t.Run("owner can cancel pending and lock is released", func(t *testing.T) {
		repo := &fakeBookingRepo{
			getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				return &domain.Booking{ID: bookingID, UserID: "u-1", ScheduleID: "s-1", SeatNumber: "A1", Status: "PENDING"}, nil
			},
			cancelFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				return &domain.Booking{ID: bookingID, Status: "CANCELLED"}, nil
			},
		}
		lock := &fakeRedisLock{}
		svc := NewBookingService(repo, lock, &fakePaymentClient{}, &fakeFleetClient{})

		b, err := svc.CancelBooking(context.Background(), "b-1", "u-1", "ROLE_PASSENGER", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if b.Status != "CANCELLED" || !lock.releaseCalled {
			t.Fatalf("expected cancelled booking and lock release, got status=%q released=%v", b.Status, lock.releaseCalled)
		}
	})

	t.Run("different passenger gets forbidden", func(t *testing.T) {
		repo := &fakeBookingRepo{
			getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				return &domain.Booking{ID: bookingID, UserID: "u-owner", CompanyID: "c-1", Status: "CONFIRMED"}, nil
			},
			cancelFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				t.Fatal("CancelBooking repo method must not be called for non-owner")
				return nil, nil
			},
		}
		svc := NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{})
		_, err := svc.CancelBooking(context.Background(), "b-1", "u-other", "ROLE_PASSENGER", "")
		if !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("expected ErrForbidden, got %v", err)
		}
	})

	t.Run("same company staff can cancel", func(t *testing.T) {
		repo := &fakeBookingRepo{
			getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				return &domain.Booking{ID: bookingID, UserID: "", CompanyID: "c-1", ScheduleID: "s-1", SeatNumber: "B2", Status: "CONFIRMED"}, nil
			},
		}
		svc := NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{})
		b, err := svc.CancelBooking(context.Background(), "b-proxy", "staff-1", "ROLE_STAFF", "c-1")
		if err != nil || b.Status != "CANCELLED" {
			t.Fatalf("expected staff cancel to succeed, got b=%+v err=%v", b, err)
		}
	})

	t.Run("boarded booking cannot be cancelled", func(t *testing.T) {
		repo := &fakeBookingRepo{
			getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				return &domain.Booking{ID: bookingID, UserID: "u-1", Status: "BOARDED"}, nil
			},
		}
		svc := NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{})
		_, err := svc.CancelBooking(context.Background(), "b-1", "u-1", "ROLE_PASSENGER", "")
		if !errors.Is(err, domain.ErrBookingNotCancellable) {
			t.Fatalf("expected ErrBookingNotCancellable, got %v", err)
		}
	})
}

func TestExpireStalePendingBookings_ReleasesLocksAndCancelsPaymentIntents(t *testing.T) {
	repo := &fakeBookingRepo{
		expireFn: func(ctx context.Context, olderThan time.Duration) ([]*domain.Booking, error) {
			return []*domain.Booking{
				{ID: "b-1", ScheduleID: "s-1", SeatNumber: "A1", Status: "EXPIRED"},
				{ID: "b-2", ScheduleID: "s-1", SeatNumber: "A2", Status: "EXPIRED"},
			}, nil
		},
	}
	lock := &fakeRedisLock{}
	pay := &fakePaymentClient{
		cancelErrByID: map[string]error{"b-1": errors.New("temporary stripe error")},
	}
	svc := NewBookingService(repo, lock, pay, &fakeFleetClient{})

	count, err := svc.ExpireStalePendingBookings(context.Background(), 10*time.Minute)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 expired bookings, got %d", count)
	}
	if len(lock.releasedKeys) != 2 {
		t.Fatalf("expected 2 released locks, got %v", lock.releasedKeys)
	}
	if len(pay.cancelledBookings) != 2 {
		t.Fatalf("expected both bookings to attempt PaymentIntent cancellation, got %v", pay.cancelledBookings)
	}
}

func TestBoardPassenger_RejectsNonConfirmed(t *testing.T) {
	repo := &fakeBookingRepo{
		boardFn: func(ctx context.Context, bookingID, staffID string) (*domain.Booking, error) {
			return nil, domain.ErrBookingTransitionFailed
		},
		getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return &domain.Booking{ID: bookingID, Status: "CANCELLED", CompanyID: "comp-1"}, nil
		},
	}
	svc := NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{})
	_, err := svc.BoardPassenger(context.Background(), "b-1", "staff-1", "comp-1", "ROLE_STAFF")
	if !errors.Is(err, domain.ErrBookingNotBoardable) {
		t.Fatalf("expected ErrBookingNotBoardable, got %v", err)
	}
}

func TestCompanyScoping_RejectsCrossCompanyStaffOps(t *testing.T) {
	repo := &fakeBookingRepo{
		getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return &domain.Booking{ID: bookingID, Status: "CONFIRMED", CompanyID: "comp-A"}, nil
		},
	}
	fleet := &fakeFleetClient{sched: &fleetpb.ScheduleResponse{Id: "sched-A", Price: 500, CompanyId: "comp-A"}}
	svc := NewBookingService(repo, &fakeRedisLock{acquireResult: true}, &fakePaymentClient{}, fleet)

	if _, err := svc.BoardPassenger(context.Background(), "b-1", "staff-B", "comp-B", "ROLE_STAFF"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for cross-company BoardPassenger, got %v", err)
	}
	if _, err := svc.ProxyBooking(context.Background(), "sched-A", "comp-B", "A1", "Abebe", "+251911000000", "staff-B", 500, "ROLE_STAFF"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for cross-company ProxyBooking, got %v", err)
	}
	if _, err := svc.GetBoardingManifest(context.Background(), "sched-A", "comp-B", "ROLE_STAFF"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for cross-company GetBoardingManifest, got %v", err)
	}
}

type multiLockFake struct {
	taken    map[string]bool
	acquired []string
	released []string
}

func (m *multiLockFake) AcquireLock(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	if m.taken[key] {
		return false, nil
	}
	m.acquired = append(m.acquired, key)
	return true, nil
}

func (m *multiLockFake) ReleaseLock(ctx context.Context, key string) error {
	m.released = append(m.released, key)
	return nil
}

func TestInitiateBatchBooking_AndGroupConfirmation(t *testing.T) {
	t.Run("creates batch with single total payment intent", func(t *testing.T) {
		var createdSeats []string
		repo := &fakeBookingRepo{
			createGroupFn: func(ctx context.Context, userID, scheduleID, companyID, seatNumber, status string, price float64, passengerName, passengerPhone, proxyBookedBy, groupID string) (*domain.Booking, error) {
				createdSeats = append(createdSeats, seatNumber)
				return &domain.Booking{ID: "b-" + seatNumber, SeatNumber: seatNumber, Price: price, GroupID: groupID, Status: status}, nil
			},
		}
		pay := &fakePaymentClient{secret: "cs_batch_123"}
		fleet := &fakeFleetClient{sched: &fleetpb.ScheduleResponse{Id: "sched-1", Price: 500, CompanyId: "comp-1"}}
		lock := &multiLockFake{taken: map[string]bool{}}

		svc := NewBookingService(repo, lock, pay, fleet)
		res, err := svc.InitiateBatchBooking(context.Background(), "u-1", "sched-1", "", []string{"B2", "A1", "A1"}, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.Bookings) != 2 || res.TotalPrice != 1000 || res.ClientSecret != "cs_batch_123" {
			t.Fatalf("unexpected batch result: %+v", res)
		}
		if pay.lastReq.Amount != 1000 || pay.lastReq.BookingId != res.GroupID {
			t.Fatalf("expected single payment intent for 1000 with group_id %q, got %+v", res.GroupID, pay.lastReq)
		}
		if len(createdSeats) != 2 || createdSeats[0] != "A1" || createdSeats[1] != "B2" {
			t.Fatalf("expected sorted deduplicated seats [A1 B2], got %v", createdSeats)
		}
	})

	t.Run("rolls back locks when one seat in batch is taken", func(t *testing.T) {
		lock := &multiLockFake{taken: map[string]bool{"seat_lock:sched-1:A2": true}}
		fleet := &fakeFleetClient{sched: &fleetpb.ScheduleResponse{Id: "sched-1", Price: 500, CompanyId: "comp-1"}}
		svc := NewBookingService(&fakeBookingRepo{}, lock, &fakePaymentClient{}, fleet)

		_, err := svc.InitiateBatchBooking(context.Background(), "u-1", "sched-1", "", []string{"A1", "A2"}, 0)
		if !errors.Is(err, domain.ErrSeatTaken) {
			t.Fatalf("expected ErrSeatTaken, got %v", err)
		}
		if len(lock.released) != 1 || lock.released[0] != "seat_lock:sched-1:A1" {
			t.Fatalf("expected A1 lock to be released on rollback, got %v", lock.released)
		}
	})

	t.Run("rejects more than maxSeatsPerBatch", func(t *testing.T) {
		svc := NewBookingService(&fakeBookingRepo{}, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{})
		_, err := svc.InitiateBatchBooking(context.Background(), "u-1", "sched-1", "", []string{"A1", "A2", "A3", "A4", "B1", "B2", "B3"}, 0)
		if !errors.Is(err, domain.ErrInvalidSeatSelection) {
			t.Fatalf("expected ErrInvalidSeatSelection, got %v", err)
		}
	})

	t.Run("confirming by group_id confirms all seats in batch", func(t *testing.T) {
		var confirmedIDs []string
		repo := &fakeBookingRepo{
			confirmFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				if bookingID == "grp-1" {
					return nil, domain.ErrBookingTransitionFailed
				}
				confirmedIDs = append(confirmedIDs, bookingID)
				return &domain.Booking{ID: bookingID, Status: "CONFIRMED"}, nil
			},
			getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				if bookingID == "grp-1" {
					return nil, domain.ErrBookingNotFound
				}
				return &domain.Booking{ID: bookingID, Status: "PENDING"}, nil
			},
			getGroupFn: func(ctx context.Context, groupID string) ([]*domain.Booking, error) {
				return []*domain.Booking{{ID: "b-1", Status: "PENDING"}, {ID: "b-2", Status: "PENDING"}}, nil
			},
		}
		svc := NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{})
		b, err := svc.ConfirmBooking(context.Background(), "grp-1", "u-1")
		if err != nil || b == nil {
			t.Fatalf("expected group confirmation to succeed, got b=%+v err=%v", b, err)
		}
		if len(confirmedIDs) != 2 || confirmedIDs[0] != "b-1" || confirmedIDs[1] != "b-2" {
			t.Fatalf("expected both b-1 and b-2 confirmed, got %v", confirmedIDs)
		}
	})
}

func TestBoardPassenger_GroupBoarding(t *testing.T) {
	t.Run("boards all seats in group when scanning one booking ID", func(t *testing.T) {
		var boardedIDs []string
		repo := &fakeBookingRepo{
			getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				return &domain.Booking{ID: "b-1", GroupID: "grp-1", SeatNumber: "B2", Status: "CONFIRMED", CompanyID: "comp-1"}, nil
			},
			getGroupFn: func(ctx context.Context, groupID string) ([]*domain.Booking, error) {
				return []*domain.Booking{
					{ID: "b-1", GroupID: "grp-1", SeatNumber: "B2", Status: "CONFIRMED", CompanyID: "comp-1"},
					{ID: "b-2", GroupID: "grp-1", SeatNumber: "A1", Status: "CONFIRMED", CompanyID: "comp-1"},
				}, nil
			},
			boardFn: func(ctx context.Context, bookingID, staffID string) (*domain.Booking, error) {
				boardedIDs = append(boardedIDs, bookingID)
				seat := "B2"
				if bookingID == "b-2" {
					seat = "A1"
				}
				return &domain.Booking{ID: bookingID, GroupID: "grp-1", SeatNumber: seat, Status: "BOARDED", CompanyID: "comp-1"}, nil
			},
		}
		svc := NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{})
		res, err := svc.BoardPassenger(context.Background(), "b-1", "staff-1", "comp-1", "ROLE_STAFF")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(boardedIDs) != 2 {
			t.Fatalf("expected 2 boarded bookings, got %v", boardedIDs)
		}
		if len(res.BoardedBookings) != 2 || res.BoardedBookings[0].SeatNumber != "A1" || res.BoardedBookings[1].SeatNumber != "B2" {
			t.Fatalf("expected sorted BoardedBookings [A1, B2], got %+v", res.BoardedBookings)
		}
	})

	t.Run("boards all seats when scanning group ID directly", func(t *testing.T) {
		var boardedIDs []string
		repo := &fakeBookingRepo{
			getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				return nil, domain.ErrBookingNotFound
			},
			getGroupFn: func(ctx context.Context, groupID string) ([]*domain.Booking, error) {
				return []*domain.Booking{
					{ID: "b-1", GroupID: "grp-1", SeatNumber: "A1", Status: "CONFIRMED", CompanyID: "comp-1"},
					{ID: "b-2", GroupID: "grp-1", SeatNumber: "A2", Status: "CONFIRMED", CompanyID: "comp-1"},
				}, nil
			},
			boardFn: func(ctx context.Context, bookingID, staffID string) (*domain.Booking, error) {
				boardedIDs = append(boardedIDs, bookingID)
				seat := "A1"
				if bookingID == "b-2" {
					seat = "A2"
				}
				return &domain.Booking{ID: bookingID, GroupID: "grp-1", SeatNumber: seat, Status: "BOARDED", CompanyID: "comp-1"}, nil
			},
		}
		svc := NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{})
		res, err := svc.BoardPassenger(context.Background(), "grp-1", "staff-1", "comp-1", "ROLE_STAFF")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(boardedIDs) != 2 || len(res.BoardedBookings) != 2 {
			t.Fatalf("expected 2 boarded bookings, got ids=%v res=%+v", boardedIDs, res.BoardedBookings)
		}
	})

	t.Run("rejects when all seats in group are already boarded", func(t *testing.T) {
		repo := &fakeBookingRepo{
			getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
				return &domain.Booking{ID: "b-1", GroupID: "grp-1", SeatNumber: "A1", Status: "BOARDED", CompanyID: "comp-1"}, nil
			},
			getGroupFn: func(ctx context.Context, groupID string) ([]*domain.Booking, error) {
				return []*domain.Booking{
					{ID: "b-1", GroupID: "grp-1", SeatNumber: "A1", Status: "BOARDED", CompanyID: "comp-1"},
					{ID: "b-2", GroupID: "grp-1", SeatNumber: "A2", Status: "BOARDED", CompanyID: "comp-1"},
				}, nil
			},
		}
		svc := NewBookingService(repo, &fakeRedisLock{}, &fakePaymentClient{}, &fakeFleetClient{})
		_, err := svc.BoardPassenger(context.Background(), "b-1", "staff-1", "comp-1", "ROLE_STAFF")
		if !errors.Is(err, domain.ErrBookingNotBoardable) {
			t.Fatalf("expected ErrBookingNotBoardable, got %v", err)
		}
	})
}

func TestCancelBooking_PendingGroupReleasesAllLocksAndIntent(t *testing.T) {
	var cancelledIDs []string
	repo := &fakeBookingRepo{
		getFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return &domain.Booking{
				ID:         "b-1",
				UserID:     "u-1",
				ScheduleID: "sched-1",
				SeatNumber: "A1",
				GroupID:    "grp-1",
				Status:     "PENDING",
			}, nil
		},
		getGroupFn: func(ctx context.Context, groupID string) ([]*domain.Booking, error) {
			return []*domain.Booking{
				{ID: "b-1", UserID: "u-1", ScheduleID: "sched-1", SeatNumber: "A1", GroupID: "grp-1", Status: "PENDING"},
				{ID: "b-2", UserID: "u-1", ScheduleID: "sched-1", SeatNumber: "A2", GroupID: "grp-1", Status: "PENDING"},
			}, nil
		},
		cancelFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			cancelledIDs = append(cancelledIDs, bookingID)
			return &domain.Booking{ID: bookingID, Status: "CANCELLED"}, nil
		},
	}
	lock := &fakeRedisLock{}
	pay := &fakePaymentClient{}
	svc := NewBookingService(repo, lock, pay, &fakeFleetClient{})

	res, err := svc.CancelBooking(context.Background(), "b-1", "u-1", "ROLE_PASSENGER", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.ID != "b-1" || res.Status != "CANCELLED" {
		t.Fatalf("unexpected cancelled result: %+v", res)
	}
	if len(cancelledIDs) != 2 {
		t.Fatalf("expected 2 cancelled bookings, got %v", cancelledIDs)
	}
	if len(lock.releasedKeys) != 2 {
		t.Fatalf("expected 2 released locks, got %v", lock.releasedKeys)
	}
	if len(pay.cancelledBookings) != 1 || pay.cancelledBookings[0] != "grp-1" {
		t.Fatalf("expected PaymentIntent cancellation for grp-1, got %v", pay.cancelledBookings)
	}
}
