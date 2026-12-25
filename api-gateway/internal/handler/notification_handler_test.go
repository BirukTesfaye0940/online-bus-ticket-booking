package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/biruk/bus-ticket/api-gateway/internal/middleware"
	pb "github.com/biruk/bus-ticket/api-gateway/internal/proto/notification"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeNotificationGatewayClient struct {
	pb.NotificationServiceClient
	lastUserReq   *pb.ListUserNotificationsRequest
	lastFailedReq *pb.ListFailedNotificationsRequest
	listResp      *pb.ListNotificationsResponse
	retryResp     *pb.RetryNotificationResponse
	retryErr      error
}

func (f *fakeNotificationGatewayClient) ListUserNotifications(ctx context.Context, in *pb.ListUserNotificationsRequest, opts ...grpc.CallOption) (*pb.ListNotificationsResponse, error) {
	f.lastUserReq = in
	return f.listResp, nil
}

func (f *fakeNotificationGatewayClient) ListFailedNotifications(ctx context.Context, in *pb.ListFailedNotificationsRequest, opts ...grpc.CallOption) (*pb.ListNotificationsResponse, error) {
	f.lastFailedReq = in
	return f.listResp, nil
}

func (f *fakeNotificationGatewayClient) RetryNotification(ctx context.Context, in *pb.RetryNotificationRequest, opts ...grpc.CallOption) (*pb.RetryNotificationResponse, error) {
	if f.retryErr != nil {
		return nil, f.retryErr
	}
	return f.retryResp, nil
}

func TestNotificationHandler_ListAndRetry(t *testing.T) {
	t.Run("lists authenticated user's notifications with pagination", func(t *testing.T) {
		client := &fakeNotificationGatewayClient{
			listResp: &pb.ListNotificationsResponse{
				Notifications: []*pb.NotificationRecord{
					{Id: "n-1", Status: "SENT", Metadata: map[string]string{"route": "Addis -> Hawassa"}},
				},
			},
		}
		h := NewNotificationHandler(client)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/notifications?limit=10&offset=5", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, "u-1"))
		rr := httptest.NewRecorder()
		h.ListMyNotifications(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", rr.Code, rr.Body.String())
		}
		if client.lastUserReq.UserId != "u-1" || client.lastUserReq.Limit != 10 || client.lastUserReq.Offset != 5 {
			t.Fatalf("unexpected query params: %+v", client.lastUserReq)
		}
		if strings.Contains(rr.Body.String(), "sensitive_code") {
			t.Fatal("history response must not contain sensitive_code")
		}
	})

	t.Run("missing user_id returns 401", func(t *testing.T) {
		h := NewNotificationHandler(&fakeNotificationGatewayClient{})
		rr := httptest.NewRecorder()
		h.ListMyNotifications(rr, httptest.NewRequest(http.MethodGet, "/api/v1/notifications", nil))
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rr.Code)
		}
	})

	t.Run("admin retry maps statuses cleanly", func(t *testing.T) {
		callRetry := func(client *fakeNotificationGatewayClient, id string) *httptest.ResponseRecorder {
			h := NewNotificationHandler(client)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/notifications/"+id+"/retry", nil)
			rctx := chi.NewRouteContext()
			rctx.URLParams.Add("id", id)
			req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
			rr := httptest.NewRecorder()
			h.RetryNotification(rr, req)
			return rr
		}

		if rr := callRetry(&fakeNotificationGatewayClient{retryResp: &pb.RetryNotificationResponse{Queued: true}}, "n-1"); rr.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rr.Code)
		}
		if rr := callRetry(&fakeNotificationGatewayClient{retryErr: status.Error(codes.NotFound, "missing")}, "n-404"); rr.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rr.Code)
		}
		if rr := callRetry(&fakeNotificationGatewayClient{retryErr: status.Error(codes.FailedPrecondition, "not retryable")}, "n-1"); rr.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d", rr.Code)
		}
	})

	t.Run("admin endpoints reject passengers via RequireRole", func(t *testing.T) {
		h := NewNotificationHandler(&fakeNotificationGatewayClient{listResp: &pb.ListNotificationsResponse{}})
		protected := middleware.RequireRole("ROLE_SUPER_ADMIN", "ROLE_BUS_WORKER_ADMIN")(http.HandlerFunc(h.ListFailedNotifications))

		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/notifications/failed", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.RoleKey, "ROLE_PASSENGER"))
		rr := httptest.NewRecorder()
		protected.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for passenger, got %d", rr.Code)
		}
	})
}
