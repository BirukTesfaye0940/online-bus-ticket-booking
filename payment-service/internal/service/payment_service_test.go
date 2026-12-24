package service

import (
	"context"
	"errors"
	"testing"

	"github.com/biruk/bus-ticket/payment-service/internal/domain"
	bookingpb "github.com/biruk/bus-ticket/payment-service/internal/proto/booking"
	"github.com/stripe/stripe-go/v78"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakePaymentRepo struct {
	txByIntent  map[string]*domain.Transaction
	txByBooking map[string]*domain.Transaction
	lastStatus  string
}

func (f *fakePaymentRepo) CreateTransaction(ctx context.Context, bookingID, userID string, amount float64, stripeIntentID, st string) (*domain.Transaction, error) {
	t := &domain.Transaction{BookingID: bookingID, UserID: userID, Amount: amount, StripeIntentID: stripeIntentID, Status: st}
	if f.txByIntent == nil {
		f.txByIntent = map[string]*domain.Transaction{}
	}
	if f.txByBooking == nil {
		f.txByBooking = map[string]*domain.Transaction{}
	}
	f.txByIntent[stripeIntentID] = t
	f.txByBooking[bookingID] = t
	return t, nil
}

func (f *fakePaymentRepo) GetTransactionByBookingID(ctx context.Context, bookingID string) (*domain.Transaction, error) {
	if t, ok := f.txByBooking[bookingID]; ok {
		return t, nil
	}
	return nil, domain.ErrTransactionNotFound
}

func (f *fakePaymentRepo) GetTransactionByIntent(ctx context.Context, stripeIntentID string) (*domain.Transaction, error) {
	if t, ok := f.txByIntent[stripeIntentID]; ok {
		return t, nil
	}
	return nil, domain.ErrTransactionNotFound
}

func (f *fakePaymentRepo) UpdateTransactionStatusByIntent(ctx context.Context, stripeIntentID, st string) (*domain.Transaction, error) {
	t, ok := f.txByIntent[stripeIntentID]
	if !ok {
		return nil, domain.ErrTransactionNotFound
	}
	t.Status = st
	f.lastStatus = st
	return t, nil
}

type fakeStripeClient struct {
	cancelledID string
	refundedID  string
	cancelErr   error
	refundErr   error
}

func (f *fakeStripeClient) CreatePaymentIntent(amount float64, currency string, metadata map[string]string) (*stripe.PaymentIntent, error) {
	return &stripe.PaymentIntent{ID: "pi_1", ClientSecret: "cs_1"}, nil
}

func (f *fakeStripeClient) CancelPaymentIntent(intentID string) (*stripe.PaymentIntent, error) {
	f.cancelledID = intentID
	if f.cancelErr != nil {
		return nil, f.cancelErr
	}
	return &stripe.PaymentIntent{ID: intentID}, nil
}

func (f *fakeStripeClient) RefundPaymentIntent(intentID string) (*stripe.Refund, error) {
	f.refundedID = intentID
	if f.refundErr != nil {
		return nil, f.refundErr
	}
	return &stripe.Refund{ID: "re_1"}, nil
}

type fakeBookingClient struct {
	bookingpb.BookingServiceClient
	confirmErr    error
	confirmCalled bool
}

func (f *fakeBookingClient) ConfirmBooking(ctx context.Context, in *bookingpb.ConfirmBookingRequest, opts ...grpc.CallOption) (*bookingpb.BookingResponse, error) {
	f.confirmCalled = true
	if f.confirmErr != nil {
		return nil, f.confirmErr
	}
	return &bookingpb.BookingResponse{Id: in.BookingId, Status: "CONFIRMED"}, nil
}

func TestCancelPaymentIntent(t *testing.T) {
	t.Run("cancels pending intent and marks transaction CANCELLED", func(t *testing.T) {
		repo := &fakePaymentRepo{
			txByBooking: map[string]*domain.Transaction{"b-1": {BookingID: "b-1", StripeIntentID: "pi_1", Status: "PENDING"}},
			txByIntent:  map[string]*domain.Transaction{"pi_1": {BookingID: "b-1", StripeIntentID: "pi_1", Status: "PENDING"}},
		}
		sc := &fakeStripeClient{}
		svc := NewPaymentService(repo, sc, &fakeBookingClient{}, "whsec")

		cancelled, st, err := svc.CancelPaymentIntent(context.Background(), "b-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !cancelled || st != "CANCELLED" || sc.cancelledID != "pi_1" || repo.lastStatus != "CANCELLED" {
			t.Fatalf("unexpected result: cancelled=%v st=%q cancelledID=%q lastStatus=%q", cancelled, st, sc.cancelledID, repo.lastStatus)
		}
	})

	t.Run("does not cancel paid intent", func(t *testing.T) {
		repo := &fakePaymentRepo{
			txByBooking: map[string]*domain.Transaction{"b-1": {BookingID: "b-1", StripeIntentID: "pi_1", Status: "PAID"}},
		}
		sc := &fakeStripeClient{}
		svc := NewPaymentService(repo, sc, &fakeBookingClient{}, "whsec")

		cancelled, st, err := svc.CancelPaymentIntent(context.Background(), "b-1")
		if err != nil || cancelled || st != "PAID" || sc.cancelledID != "" {
			t.Fatalf("expected paid intent not to be cancelled: cancelled=%v st=%q err=%v", cancelled, st, err)
		}
	})

	t.Run("missing transaction returns NOT_FOUND cleanly", func(t *testing.T) {
		svc := NewPaymentService(&fakePaymentRepo{}, &fakeStripeClient{}, &fakeBookingClient{}, "whsec")
		cancelled, st, err := svc.CancelPaymentIntent(context.Background(), "missing")
		if err != nil || cancelled || st != "NOT_FOUND" {
			t.Fatalf("expected NOT_FOUND with nil error, got cancelled=%v st=%q err=%v", cancelled, st, err)
		}
	})
}

func TestConfirmPayment_LatePaymentRefundOrFlagReturnsNil(t *testing.T) {
	t.Run("normal confirm marks PAID", func(t *testing.T) {
		tx := &domain.Transaction{BookingID: "b-1", UserID: "u-1", StripeIntentID: "pi_1", Status: "PENDING"}
		repo := &fakePaymentRepo{txByIntent: map[string]*domain.Transaction{"pi_1": tx}}
		sc := &fakeStripeClient{}
		svc := NewPaymentService(repo, sc, &fakeBookingClient{}, "whsec")

		if err := svc.ConfirmPayment(context.Background(), "pi_1"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tx.Status != "PAID" || sc.refundedID != "" {
			t.Fatalf("expected PAID without refund, got status=%q refundedID=%q", tx.Status, sc.refundedID)
		}
	})

	t.Run("expired booking triggers refund and returns nil", func(t *testing.T) {
		tx := &domain.Transaction{BookingID: "b-1", UserID: "u-1", StripeIntentID: "pi_exp", Status: "PENDING"}
		repo := &fakePaymentRepo{txByIntent: map[string]*domain.Transaction{"pi_exp": tx}}
		sc := &fakeStripeClient{}
		bc := &fakeBookingClient{confirmErr: status.Error(codes.FailedPrecondition, "booking cannot be confirmed: EXPIRED")}
		svc := NewPaymentService(repo, sc, bc, "whsec")

		if err := svc.ConfirmPayment(context.Background(), "pi_exp"); err != nil {
			t.Fatalf("expected webhook success (nil err), got %v", err)
		}
		if sc.refundedID != "pi_exp" || tx.Status != "REFUNDED" {
			t.Fatalf("expected REFUNDED for pi_exp, got status=%q refundedID=%q", tx.Status, sc.refundedID)
		}
	})

	t.Run("cancelled booking with refund failure flags NEEDS_REFUND and returns nil", func(t *testing.T) {
		tx := &domain.Transaction{BookingID: "b-1", UserID: "u-1", StripeIntentID: "pi_can", Status: "PENDING"}
		repo := &fakePaymentRepo{txByIntent: map[string]*domain.Transaction{"pi_can": tx}}
		sc := &fakeStripeClient{refundErr: errors.New("stripe refund error")}
		bc := &fakeBookingClient{confirmErr: status.Error(codes.FailedPrecondition, "booking cannot be confirmed: CANCELLED")}
		svc := NewPaymentService(repo, sc, bc, "whsec")

		if err := svc.ConfirmPayment(context.Background(), "pi_can"); err != nil {
			t.Fatalf("expected webhook success (nil err) even when refund fails, got %v", err)
		}
		if tx.Status != "NEEDS_REFUND" {
			t.Fatalf("expected NEEDS_REFUND, got %q", tx.Status)
		}
	})

	t.Run("transient booking error propagates for Stripe retry", func(t *testing.T) {
		tx := &domain.Transaction{BookingID: "b-1", UserID: "u-1", StripeIntentID: "pi_tmp", Status: "PENDING"}
		repo := &fakePaymentRepo{txByIntent: map[string]*domain.Transaction{"pi_tmp": tx}}
		bc := &fakeBookingClient{confirmErr: status.Error(codes.Unavailable, "booking service down")}
		svc := NewPaymentService(repo, &fakeStripeClient{}, bc, "whsec")

		if err := svc.ConfirmPayment(context.Background(), "pi_tmp"); err == nil {
			t.Fatal("expected error for transient outage so Stripe retries")
		}
		if tx.Status != "PENDING" {
			t.Fatalf("expected status to stay PENDING on transient failure, got %q", tx.Status)
		}
	})
}
