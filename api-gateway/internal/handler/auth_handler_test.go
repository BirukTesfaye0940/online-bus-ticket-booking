package handler

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	pb "github.com/biruk/bus-ticket/api-gateway/internal/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeAuthGatewayClient struct {
	pb.AuthServiceClient
	verifyResp *pb.VerifyEmailResponse
	verifyErr  error
	resendResp *pb.ResendVerificationResponse
	resendErr  error
}

func (f *fakeAuthGatewayClient) VerifyEmail(ctx context.Context, in *pb.VerifyEmailRequest, opts ...grpc.CallOption) (*pb.VerifyEmailResponse, error) {
	if f.verifyErr != nil {
		return nil, f.verifyErr
	}
	return f.verifyResp, nil
}

func (f *fakeAuthGatewayClient) ResendVerification(ctx context.Context, in *pb.ResendVerificationRequest, opts ...grpc.CallOption) (*pb.ResendVerificationResponse, error) {
	if f.resendErr != nil {
		return nil, f.resendErr
	}
	return f.resendResp, nil
}

func TestAuthHandler_VerifyAndResend(t *testing.T) {
	t.Run("verify email succeeds with 200", func(t *testing.T) {
		h := NewAuthHandler(&fakeAuthGatewayClient{verifyResp: &pb.VerifyEmailResponse{Verified: true}})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/verify-email", bytes.NewBufferString(`{"email":"y@example.com","code":"123456"}`))
		rr := httptest.NewRecorder()
		h.VerifyEmail(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", rr.Code, rr.Body.String())
		}
	})

	t.Run("verify email maps too many attempts to 429 and invalid code to 400", func(t *testing.T) {
		h429 := NewAuthHandler(&fakeAuthGatewayClient{verifyErr: status.Error(codes.ResourceExhausted, "too many attempts")})
		rr429 := httptest.NewRecorder()
		h429.VerifyEmail(rr429, httptest.NewRequest(http.MethodPost, "/api/v1/auth/verify-email", bytes.NewBufferString(`{"email":"y@example.com","code":"000000"}`)))
		if rr429.Code != http.StatusTooManyRequests {
			t.Fatalf("expected 429, got %d", rr429.Code)
		}

		h400 := NewAuthHandler(&fakeAuthGatewayClient{verifyErr: status.Error(codes.InvalidArgument, "invalid code")})
		rr400 := httptest.NewRecorder()
		h400.VerifyEmail(rr400, httptest.NewRequest(http.MethodPost, "/api/v1/auth/verify-email", bytes.NewBufferString(`{"email":"y@example.com","code":"000000"}`)))
		if rr400.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rr400.Code)
		}
	})

	t.Run("resend maps already verified to 409 and success to 200", func(t *testing.T) {
		h409 := NewAuthHandler(&fakeAuthGatewayClient{resendErr: status.Error(codes.FailedPrecondition, "already verified")})
		rr409 := httptest.NewRecorder()
		h409.ResendVerification(rr409, httptest.NewRequest(http.MethodPost, "/api/v1/auth/resend-verification", bytes.NewBufferString(`{"email":"y@example.com"}`)))
		if rr409.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d", rr409.Code)
		}

		h200 := NewAuthHandler(&fakeAuthGatewayClient{resendResp: &pb.ResendVerificationResponse{Sent: true, Message: "verification code sent"}})
		rr200 := httptest.NewRecorder()
		h200.ResendVerification(rr200, httptest.NewRequest(http.MethodPost, "/api/v1/auth/resend-verification", bytes.NewBufferString(`{"email":"y@example.com"}`)))
		if rr200.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rr200.Code)
		}
	})
}
