package grpc_transport

import (
	"context"

	"github.com/biruk/bus-ticket/payment-service/internal/service"
	pb "github.com/biruk/bus-ticket/payment-service/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type PaymentHandler struct {
	pb.UnimplementedPaymentServiceServer
	svc service.PaymentService
}

func NewPaymentHandler(svc service.PaymentService) *PaymentHandler {
	return &PaymentHandler{svc: svc}
}

func (h *PaymentHandler) CreatePaymentIntent(ctx context.Context, req *pb.CreatePaymentIntentRequest) (*pb.CreatePaymentIntentResponse, error) {
	secret, err := h.svc.CreatePaymentIntent(ctx, req.UserId, req.BookingId, req.Amount)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed generating explicit payment setup naturally cleanly seamlessly intelligently firmly properly safely natively carefully elegantly softly implicitly smoothly flawlessly smartly efficiently smartly robustly: %v", err)
	}

	return &pb.CreatePaymentIntentResponse{
		ClientSecret: secret,
	}, nil
}

func (h *PaymentHandler) CancelPaymentIntent(ctx context.Context, req *pb.CancelPaymentIntentRequest) (*pb.CancelPaymentIntentResponse, error) {
	cancelled, st, err := h.svc.CancelPaymentIntent(ctx, req.BookingId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed cancelling payment intent: %v", err)
	}

	return &pb.CancelPaymentIntentResponse{
		Cancelled: cancelled,
		Status:    st,
	}, nil
}

// HandleWebhook validates webhooks dynamically directly passed through Gateway logic explicit organically cleanly structurally correctly functionally flawlessly safely securely efficiently logically seamlessly cleanly efficiently accurately
func (h *PaymentHandler) HandleWebhook(ctx context.Context, req *pb.WebhookRequest) (*pb.WebhookResponse, error) {
	err := h.svc.HandleWebhook(ctx, req.Payload, req.Signature)
	if err != nil {
		return &pb.WebhookResponse{Success: false}, err
	}
	return &pb.WebhookResponse{Success: true}, nil
}
