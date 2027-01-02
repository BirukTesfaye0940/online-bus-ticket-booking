package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	pb "github.com/biruk/bus-ticket/api-gateway/internal/proto"
	bookingpb "github.com/biruk/bus-ticket/api-gateway/internal/proto/booking"
	fleetpb "github.com/biruk/bus-ticket/api-gateway/internal/proto/fleet"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

type stubAuthClient struct {
	pb.AuthServiceClient
	role      pb.Role
	companyID string
}

func (s *stubAuthClient) ValidateToken(ctx context.Context, in *pb.ValidateTokenRequest, opts ...grpc.CallOption) (*pb.ValidateTokenResponse, error) {
	return &pb.ValidateTokenResponse{
		Valid:     true,
		UserId:    "u-1",
		Role:      s.role,
		CompanyId: s.companyID,
	}, nil
}
func (s *stubAuthClient) ListCompanies(ctx context.Context, in *pb.ListCompaniesRequest, opts ...grpc.CallOption) (*pb.ListCompaniesResponse, error) {
	return &pb.ListCompaniesResponse{}, nil
}
func (s *stubAuthClient) ListStaff(ctx context.Context, in *pb.ListStaffRequest, opts ...grpc.CallOption) (*pb.ListStaffResponse, error) {
	return &pb.ListStaffResponse{}, nil
}
func (s *stubAuthClient) ListOperators(ctx context.Context, in *pb.ListOperatorsRequest, opts ...grpc.CallOption) (*pb.ListOperatorsResponse, error) {
	return &pb.ListOperatorsResponse{}, nil
}

type stubBookingClient struct {
	bookingpb.BookingServiceClient
	lastMetricsReq *bookingpb.GetMetricsRequest
}

func (s *stubBookingClient) GetMetrics(ctx context.Context, in *bookingpb.GetMetricsRequest, opts ...grpc.CallOption) (*bookingpb.BookingMetricsResponse, error) {
	s.lastMetricsReq = in
	return &bookingpb.BookingMetricsResponse{}, nil
}

type stubFleetClient struct {
	fleetpb.FleetServiceClient
	lastMetricsReq *fleetpb.GetMetricsRequest
}

func (s *stubFleetClient) GetMetrics(ctx context.Context, in *fleetpb.GetMetricsRequest, opts ...grpc.CallOption) (*fleetpb.FleetMetricsResponse, error) {
	s.lastMetricsReq = in
	return &fleetpb.FleetMetricsResponse{}, nil
}

func TestMultiTenantRouterACLs(t *testing.T) {
	cases := []struct {
		name       string
		role       pb.Role
		companyID  string
		method     string
		path       string
		wantStatus int
	}{
		{"staff cannot view booking metrics", pb.Role_ROLE_STAFF, "comp-1", http.MethodGet, "/api/v1/bookings/metrics", http.StatusForbidden},
		{"operator admin can view booking metrics", pb.Role_ROLE_BUS_WORKER_ADMIN, "comp-1", http.MethodGet, "/api/v1/bookings/metrics", http.StatusOK},
		{"super admin can view booking metrics", pb.Role_ROLE_SUPER_ADMIN, "", http.MethodGet, "/api/v1/bookings/metrics", http.StatusOK},
		{"operator admin cannot list companies", pb.Role_ROLE_BUS_WORKER_ADMIN, "comp-1", http.MethodGet, "/api/v1/auth/admin/companies", http.StatusForbidden},
		{"super admin can list companies", pb.Role_ROLE_SUPER_ADMIN, "", http.MethodGet, "/api/v1/auth/admin/companies", http.StatusOK},
		{"operator admin cannot create operator", pb.Role_ROLE_BUS_WORKER_ADMIN, "comp-1", http.MethodPost, "/api/v1/auth/admin/operators", http.StatusForbidden},
		{"operator admin cannot list operators", pb.Role_ROLE_BUS_WORKER_ADMIN, "comp-1", http.MethodGet, "/api/v1/auth/admin/operators", http.StatusForbidden},
		{"super admin can list operators", pb.Role_ROLE_SUPER_ADMIN, "", http.MethodGet, "/api/v1/auth/admin/operators", http.StatusOK},
		{"super admin cannot create staff", pb.Role_ROLE_SUPER_ADMIN, "", http.MethodPost, "/api/v1/auth/admin/staff", http.StatusForbidden},
		{"operator admin can list staff", pb.Role_ROLE_BUS_WORKER_ADMIN, "comp-1", http.MethodGet, "/api/v1/auth/admin/staff", http.StatusOK},
		{"super admin can list staff", pb.Role_ROLE_SUPER_ADMIN, "", http.MethodGet, "/api/v1/auth/admin/staff", http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			auth := &stubAuthClient{role: tc.role, companyID: tc.companyID}
			booking := &stubBookingClient{}
			fleet := &stubFleetClient{}
			r := New(auth, fleet, booking, nil, nil, zap.NewNop(), 100, 100, "*")

			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer fake-token")
			rr := httptest.NewRecorder()
			r.ServeHTTP(rr, req)

			if rr.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d (%s)", tc.wantStatus, rr.Code, rr.Body.String())
			}
		})
	}

	t.Run("super admin metrics clears zero UUID", func(t *testing.T) {
		auth := &stubAuthClient{role: pb.Role_ROLE_SUPER_ADMIN, companyID: "00000000-0000-0000-0000-000000000000"}
		booking := &stubBookingClient{}
		fleet := &stubFleetClient{}
		r := New(auth, fleet, booking, nil, nil, zap.NewNop(), 100, 100, "*")

		for _, path := range []string{"/api/v1/bookings/metrics", "/api/v1/fleet/metrics"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Authorization", "Bearer fake-token")
			rr := httptest.NewRecorder()
			r.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("%s expected 200, got %d", path, rr.Code)
			}
		}
		if booking.lastMetricsReq == nil || booking.lastMetricsReq.CompanyId != "" {
			t.Fatalf("expected empty company_id for super admin booking metrics, got %+v", booking.lastMetricsReq)
		}
		if fleet.lastMetricsReq == nil || fleet.lastMetricsReq.CompanyId != "" {
			t.Fatalf("expected empty company_id for super admin fleet metrics, got %+v", fleet.lastMetricsReq)
		}
	})
}
