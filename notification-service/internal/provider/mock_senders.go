package provider

import (
	"context"

	"go.uber.org/zap"
)

// MockSMSSender logs SMS delivery metadata for local development.
// Replace with an AfroMessage/Twilio adapter implementing SMSSender for production.
type MockSMSSender struct {
	logger *zap.Logger
}

func NewMockSMSSender(logger *zap.Logger) *MockSMSSender {
	return &MockSMSSender{logger: logger}
}

func (m *MockSMSSender) Send(ctx context.Context, msg SMSMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fields := []zap.Field{
		zap.String("to", msg.To),
		zap.Bool("sensitive", msg.Sensitive),
	}
	if !msg.Sensitive {
		fields = append(fields, zap.String("body", msg.Body))
	}
	m.logger.Info("mock SMS sent", fields...)
	return nil
}

// MockPushSender logs push notification metadata for local development.
// Device tokens and FCM integration are deferred; this satisfies the PushSender interface.
type MockPushSender struct {
	logger *zap.Logger
}

func NewMockPushSender(logger *zap.Logger) *MockPushSender {
	return &MockPushSender{logger: logger}
}

func (m *MockPushSender) Send(ctx context.Context, msg PushMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.logger.Info("mock push notification sent",
		zap.String("to", msg.To),
		zap.String("title", msg.Title),
		zap.String("body", msg.Body),
	)
	return nil
}
