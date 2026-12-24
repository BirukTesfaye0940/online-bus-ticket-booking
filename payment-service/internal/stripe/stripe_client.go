package stripeclient

import (
	"fmt"

	"github.com/stripe/stripe-go/v78"
	"github.com/stripe/stripe-go/v78/paymentintent"
	"github.com/stripe/stripe-go/v78/refund"
)

type StripeClient interface {
	CreatePaymentIntent(amount float64, currency string, metadata map[string]string) (*stripe.PaymentIntent, error)
	CancelPaymentIntent(intentID string) (*stripe.PaymentIntent, error)
	RefundPaymentIntent(intentID string) (*stripe.Refund, error)
}

type stripeImpl struct{}

func NewStripeClient(secretKey string) StripeClient {
	stripe.Key = secretKey
	return &stripeImpl{}
}

func (s *stripeImpl) CreatePaymentIntent(amount float64, currency string, metadata map[string]string) (*stripe.PaymentIntent, error) {
	// Scaling abstract value (e.g., dollars, birr) firmly into lowest units safely
	amountInScalingTarget := int64(amount * 100)

	params := &stripe.PaymentIntentParams{
		Amount:   stripe.Int64(amountInScalingTarget),
		Currency: stripe.String(currency),
	}

	for k, v := range metadata {
		params.AddMetadata(k, v)
	}

	intent, err := paymentintent.New(params)
	if err != nil {
		return nil, fmt.Errorf("failed creating stripe payment intent: %w", err)
	}

	return intent, nil
}

func (s *stripeImpl) CancelPaymentIntent(intentID string) (*stripe.PaymentIntent, error) {
	intent, err := paymentintent.Cancel(intentID, nil)
	if err != nil {
		return nil, fmt.Errorf("failed cancelling stripe payment intent %s: %w", intentID, err)
	}
	return intent, nil
}

func (s *stripeImpl) RefundPaymentIntent(intentID string) (*stripe.Refund, error) {
	params := &stripe.RefundParams{
		PaymentIntent: stripe.String(intentID),
	}
	r, err := refund.New(params)
	if err != nil {
		return nil, fmt.Errorf("failed refunding stripe payment intent %s: %w", intentID, err)
	}
	return r, nil
}
