package handler

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	pb "github.com/biruk/bus-ticket/api-gateway/internal/proto/fleet"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"
)

type fakeGatewayFleetClient struct {
	pb.FleetServiceClient
	lastListRoutesReq    *pb.ListRoutesRequest
	lastListSchedulesReq *pb.ListSchedulesRequest
	lastListSeatsReq     *pb.ListBusSeatsRequest
	lastCreateSeatReq    *pb.CreateSeatLayoutRequest
}

func (f *fakeGatewayFleetClient) ListRoutes(ctx context.Context, in *pb.ListRoutesRequest, opts ...grpc.CallOption) (*pb.ListRoutesResponse, error) {
	f.lastListRoutesReq = in
	return &pb.ListRoutesResponse{}, nil
}

func (f *fakeGatewayFleetClient) ListSchedules(ctx context.Context, in *pb.ListSchedulesRequest, opts ...grpc.CallOption) (*pb.ListSchedulesResponse, error) {
	f.lastListSchedulesReq = in
	return &pb.ListSchedulesResponse{}, nil
}

func (f *fakeGatewayFleetClient) ListBusSeats(ctx context.Context, in *pb.ListBusSeatsRequest, opts ...grpc.CallOption) (*pb.ListBusSeatsResponse, error) {
	f.lastListSeatsReq = in
	return &pb.ListBusSeatsResponse{
		Seats: []*pb.SeatLayoutResponse{
			{Id: "s-1", BusId: in.BusId, SeatNumber: "A1", IsWindow: true, IsAisle: false},
		},
	}, nil
}

func (f *fakeGatewayFleetClient) CreateSeatLayout(ctx context.Context, in *pb.CreateSeatLayoutRequest, opts ...grpc.CallOption) (*pb.SeatLayoutResponse, error) {
	f.lastCreateSeatReq = in
	return &pb.SeatLayoutResponse{
		Id:         "s-1",
		BusId:      in.BusId,
		SeatNumber: in.SeatNumber,
		IsWindow:   in.IsWindow,
		IsAisle:    in.IsAisle,
	}, nil
}

func TestFleetHandler_PaginationAndSeats(t *testing.T) {
	t.Run("forwards limit and offset on routes and schedules", func(t *testing.T) {
		client := &fakeGatewayFleetClient{}
		h := NewFleetHandler(client)

		rrRoutes := httptest.NewRecorder()
		h.ListRoutes(rrRoutes, httptest.NewRequest(http.MethodGet, "/api/v1/fleet/routes?limit=50&offset=10", nil))
		if rrRoutes.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rrRoutes.Code)
		}
		if client.lastListRoutesReq == nil || client.lastListRoutesReq.Limit != 50 || client.lastListRoutesReq.Offset != 10 {
			t.Fatalf("unexpected routes request: %+v", client.lastListRoutesReq)
		}

		rrSched := httptest.NewRecorder()
		h.ListSchedules(rrSched, httptest.NewRequest(http.MethodGet, "/api/v1/fleet/schedules?limit=25&offset=5", nil))
		if rrSched.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rrSched.Code)
		}
		if client.lastListSchedulesReq == nil || client.lastListSchedulesReq.Limit != 25 || client.lastListSchedulesReq.Offset != 5 {
			t.Fatalf("unexpected schedules request: %+v", client.lastListSchedulesReq)
		}
	})

	t.Run("lists and creates bus seats", func(t *testing.T) {
		client := &fakeGatewayFleetClient{}
		h := NewFleetHandler(client)

		getReq := httptest.NewRequest(http.MethodGet, "/api/v1/fleet/buses/bus-1/seats", nil)
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("bus_id", "bus-1")
		getReq = getReq.WithContext(context.WithValue(getReq.Context(), chi.RouteCtxKey, rctx))
		rrGet := httptest.NewRecorder()
		h.ListBusSeats(rrGet, getReq)
		if rrGet.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rrGet.Code)
		}
		if client.lastListSeatsReq == nil || client.lastListSeatsReq.BusId != "bus-1" {
			t.Fatalf("unexpected ListBusSeats request: %+v", client.lastListSeatsReq)
		}

		postReq := httptest.NewRequest(http.MethodPost, "/api/v1/fleet/buses/bus-1/seats", bytes.NewBufferString(`{"seat_number":"A1","is_window":true,"is_aisle":false}`))
		rctx2 := chi.NewRouteContext()
		rctx2.URLParams.Add("bus_id", "bus-1")
		postReq = postReq.WithContext(context.WithValue(postReq.Context(), chi.RouteCtxKey, rctx2))
		rrPost := httptest.NewRecorder()
		h.CreateSeatLayout(rrPost, postReq)
		if rrPost.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d (%s)", rrPost.Code, rrPost.Body.String())
		}
		if client.lastCreateSeatReq == nil || client.lastCreateSeatReq.BusId != "bus-1" || client.lastCreateSeatReq.SeatNumber != "A1" || !client.lastCreateSeatReq.IsWindow {
			t.Fatalf("unexpected CreateSeatLayout request: %+v", client.lastCreateSeatReq)
		}
	})
}
