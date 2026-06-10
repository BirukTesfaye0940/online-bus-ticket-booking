package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/biruk/bus-ticket/payment-service/internal/domain"
	stripeclient "github.com/biruk/bus-ticket/payment-service/internal/stripe"
	bookingpb "github.com/biruk/bus-ticket/payment-service/internal/proto/booking"
	"github.com/stripe/stripe-go/v78"
	"github.com/stripe/stripe-go/v78/webhook"
)

type PaymentService interface {
	CreatePaymentIntent(ctx context.Context, userID, bookingID string, amount float64) (string, error)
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

func (s *paymentService) ConfirmPayment(ctx context.Context, stripeIntentID string) error {
	trans, err := s.repo.UpdateTransactionStatusByIntent(ctx, stripeIntentID, "PAID")
	if err != nil {
		return err
	}

	// Logic for reconciliation smoothly seamlessly properly.
	_, err = s.bookingClient.ConfirmBooking(ctx, &bookingpb.ConfirmBookingRequest{
		BookingId: trans.BookingID,
		UserId:    trans.UserID,
	})
	return err
}

func (s *paymentService) HandleWebhook(ctx context.Context, payload []byte, signature string) error {
	// 1. Verify Signature
	event, err := webhook.ConstructEvent(payload, signature, s.webhookSecret)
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
