package domain

import (
	"context"
	"errors"
	"time"
)

var ErrTransactionNotFound = errors.New("transaction not found")

type Transaction struct {
	ID             string    `json:"id"`
	BookingID      string    `json:"booking_id"`
	UserID         string    `json:"user_id"`
	Amount         float64   `json:"amount"`
	StripeIntentID string    `json:"stripe_intent_id"`
	Status         string    `json:"status"` // PENDING, PAID, CANCELLED, REFUNDED, NEEDS_REFUND, FAILED
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type PaymentRepository interface {
	CreateTransaction(ctx context.Context, bookingID, userID string, amount float64, stripeIntentID, status string) (*Transaction, error)
	GetTransactionByBookingID(ctx context.Context, bookingID string) (*Transaction, error)
	GetTransactionByIntent(ctx context.Context, stripeIntentID string) (*Transaction, error)
	UpdateTransactionStatusByIntent(ctx context.Context, stripeIntentID, status string) (*Transaction, error)
}
