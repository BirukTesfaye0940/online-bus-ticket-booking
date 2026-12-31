package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/biruk/bus-ticket/payment-service/internal/domain"
	bookingpb "github.com/biruk/bus-ticket/payment-service/internal/proto/booking"
	stripeclient "github.com/biruk/bus-ticket/payment-service/internal/stripe"
	"github.com/stripe/stripe-go/v78"
	"github.com/stripe/stripe-go/v78/webhook"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type PaymentService interface {
	CreatePaymentIntent(ctx context.Context, userID, bookingID string, amount float64) (string, error)
	CancelPaymentIntent(ctx context.Context, bookingID string) (bool, string, error)
	ConfirmPayment(ctx context.Context, stripeIntentID string) error
	HandleWebhook(ctx context.Context, payload []byte, signature string) error
}

type paymentService struct {
	repo          domain.PaymentRepository
	stripeClient  stripeclient.StripeClient
	bookingClient bookingpb.BookingServiceClient
	webhookSecret string
}

func NewPaymentService(r domain.PaymentRepository, sc stripeclient.StripeClient, bc bookingpb.BookingServiceClient, secret string) PaymentService {
	return &paymentService{
		repo:          r,
		stripeClient:  sc,
		bookingClient: bc,
		webhookSecret: secret,
	}
}

func (s *paymentService) CreatePaymentIntent(ctx context.Context, userID, bookingID string, amount float64) (string, error) {
	intent, err := s.stripeClient.CreatePaymentIntent(amount, "etb", map[string]string{
		"booking_id": bookingID,
		"user_id":    userID,
	})
	if err != nil {
		return "", err
	}

	_, err = s.repo.CreateTransaction(ctx, bookingID, userID, amount, intent.ID, "PENDING")
	if err != nil {
		return "", err
	}

	return intent.ClientSecret, nil
}

func (s *paymentService) CancelPaymentIntent(ctx context.Context, bookingID string) (bool, string, error) {
	trans, err := s.repo.GetTransactionByBookingID(ctx, bookingID)
	if err != nil {
		if errors.Is(err, domain.ErrTransactionNotFound) {
			return false, "NOT_FOUND", nil
		}
		return false, "", err
	}

	switch trans.Status {
	case "CANCELLED", "PAID", "REFUNDED", "NEEDS_REFUND":
		return false, trans.Status, nil
	}

	if _, err := s.stripeClient.CancelPaymentIntent(trans.StripeIntentID); err != nil {
		return false, "", err
	}

	if _, err := s.repo.UpdateTransactionStatusByIntent(ctx, trans.StripeIntentID, "CANCELLED"); err != nil {
		return false, "", err
	}

	return true, "CANCELLED", nil
}

func (s *paymentService) ConfirmPayment(ctx context.Context, stripeIntentID string) error {
	trans, err := s.repo.GetTransactionByIntent(ctx, stripeIntentID)
	if err != nil {
		return err
	}

	// Idempotent: late payment already refunded or flagged for refund.
	if trans.Status == "REFUNDED" || trans.Status == "NEEDS_REFUND" {
		return nil
	}

	_, err = s.bookingClient.ConfirmBooking(ctx, &bookingpb.ConfirmBookingRequest{
		BookingId: trans.BookingID,
		UserId:    trans.UserID,
	})
	if err == nil {
		if trans.Status != "PAID" {
			_, err = s.repo.UpdateTransactionStatusByIntent(ctx, stripeIntentID, "PAID")
			return err
		}
		return nil
	}

	// Late payment arrived for an expired or cancelled booking: refund (or flag) and still ack webhook.
	if isExpiredOrCancelledBookingErr(err) {
		if _, refundErr := s.stripeClient.RefundPaymentIntent(stripeIntentID); refundErr != nil {
			_, _ = s.repo.UpdateTransactionStatusByIntent(ctx, stripeIntentID, "NEEDS_REFUND")
			return nil
		}
		_, _ = s.repo.UpdateTransactionStatusByIntent(ctx, stripeIntentID, "REFUNDED")
		return nil
	}

	return err
}

func isExpiredOrCancelledBookingErr(err error) bool {
	if status.Code(err) != codes.FailedPrecondition {
		return false
	}
	msg := strings.ToUpper(err.Error())
	return strings.Contains(msg, "EXPIRED") || strings.Contains(msg, "CANCELLED")
}

func (s *paymentService) HandleWebhook(ctx context.Context, payload []byte, signature string) error {
	// 1. Verify Signature (ignore Stripe CLI / account API version differences)
	event, err := webhook.ConstructEventWithOptions(payload, signature, s.webhookSecret, webhook.ConstructEventOptions{
		IgnoreAPIVersionMismatch: true,
	})
	if err != nil {
		return fmt.Errorf("bad signature: %w", err)
	}

	// 2. Identify Intent
	if event.Type == "payment_intent.succeeded" {
		var intent stripe.PaymentIntent
		err := json.Unmarshal(event.Data.Raw, &intent)
		if err != nil {
			return err
		}
		return s.ConfirmPayment(ctx, intent.ID)
	}

	return nil
}
