package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/biruk/bus-ticket/api-gateway/internal/middleware"
	pb "github.com/biruk/bus-ticket/api-gateway/internal/proto/booking"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeGatewayBookingClient struct {
	pb.BookingServiceClient
	lastCancelReq *pb.CancelBookingRequest
	cancelResp    *pb.BookingResponse
	cancelErr     error
}

func (f *fakeGatewayBookingClient) CancelBooking(ctx context.Context, in *pb.CancelBookingRequest, opts ...grpc.CallOption) (*pb.BookingResponse, error) {
	f.lastCancelReq = in
	if f.cancelErr != nil {
		return nil, f.cancelErr
	}
	return f.cancelResp, nil
}

func newCancelRequest(id, userID, role, companyID string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/bookings/"+id+"/cancel", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id)
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	if userID != "" {
		ctx = context.WithValue(ctx, middleware.UserIDKey, userID)
	}
	if role != "" {
		ctx = context.WithValue(ctx, middleware.RoleKey, role)
	}
	if companyID != "" {
		ctx = context.WithValue(ctx, middleware.CompanyIDKey, companyID)
	}
	return req.WithContext(ctx)
}

func TestBookingHandler_CancelBooking(t *testing.T) {
	t.Run("forwards identity and returns 200", func(t *testing.T) {
		client := &fakeGatewayBookingClient{
			cancelResp: &pb.BookingResponse{Id: "b-1", Status: "CANCELLED"},
		}
		h := NewBookingHandler(client)
		rr := httptest.NewRecorder()
		h.CancelBooking(rr, newCancelRequest("b-1", "u-1", "ROLE_PASSENGER", "c-1"))

		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", rr.Code, rr.Body.String())
		}
		if client.lastCancelReq == nil || client.lastCancelReq.BookingId != "b-1" || client.lastCancelReq.UserId != "u-1" || client.lastCancelReq.Role != "ROLE_PASSENGER" || client.lastCancelReq.CompanyId != "c-1" {
			t.Fatalf("unexpected forwarded request: %+v", client.lastCancelReq)
		}
	})

	t.Run("maps forbidden to 403", func(t *testing.T) {
		client := &fakeGatewayBookingClient{
			cancelErr: status.Error(codes.PermissionDenied, "not authorized"),
		}
		h := NewBookingHandler(client)
		rr := httptest.NewRecorder()
		h.CancelBooking(rr, newCancelRequest("b-1", "u-2", "ROLE_PASSENGER", ""))
		if rr.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rr.Code)
		}
	})

	t.Run("maps not found to 404 and conflict to 409", func(t *testing.T) {
		hNF := NewBookingHandler(&fakeGatewayBookingClient{cancelErr: status.Error(codes.NotFound, "missing")})
		rrNF := httptest.NewRecorder()
		hNF.CancelBooking(rrNF, newCancelRequest("b-404", "u-1", "ROLE_PASSENGER", ""))
		if rrNF.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rrNF.Code)
		}

		hC := NewBookingHandler(&fakeGatewayBookingClient{cancelErr: status.Error(codes.FailedPrecondition, "boarded")})
		rrC := httptest.NewRecorder()
		hC.CancelBooking(rrC, newCancelRequest("b-1", "u-1", "ROLE_PASSENGER", ""))
		if rrC.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d", rrC.Code)
		}
	})

	t.Run("missing user_id returns 401", func(t *testing.T) {
		h := NewBookingHandler(&fakeGatewayBookingClient{})
		rr := httptest.NewRecorder()
		h.CancelBooking(rr, newCancelRequest("b-1", "", "", ""))
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rr.Code)
		}
	})
}
