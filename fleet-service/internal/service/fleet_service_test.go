package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/biruk/bus-ticket/fleet-service/internal/domain"
)

type fakeFleetRepo struct {
	buses          map[string]*domain.Bus
	routes         map[string]*domain.Route
	lastCompanyID  string
	createdSched   *domain.Schedule
}

func (f *fakeFleetRepo) CreateBus(ctx context.Context, plate, operator string, capacity int32, companyID string) (*domain.Bus, error) {
	return &domain.Bus{ID: "bus-1", PlateNumber: plate, OperatorName: operator, Capacity: capacity, CompanyID: companyID}, nil
}
func (f *fakeFleetRepo) GetBus(ctx context.Context, id string) (*domain.Bus, error) {
	if b, ok := f.buses[id]; ok {
		return b, nil
	}
	return nil, errors.New("bus not found")
}
func (f *fakeFleetRepo) ListBuses(ctx context.Context, limit, offset int32, companyID string) ([]*domain.Bus, error) {
	f.lastCompanyID = companyID
	return nil, nil
}
func (f *fakeFleetRepo) CreateRoute(ctx context.Context, req *domain.Route) (*domain.Route, error) {
	return req, nil
}
func (f *fakeFleetRepo) GetRoute(ctx context.Context, id string) (*domain.Route, error) {
	if r, ok := f.routes[id]; ok {
		return r, nil
	}
	return nil, errors.New("route not found")
}
func (f *fakeFleetRepo) ListRoutes(ctx context.Context, limit, offset int32, companyID string) ([]*domain.Route, error) {
	f.lastCompanyID = companyID
	return nil, nil
}
func (f *fakeFleetRepo) CreateSchedule(ctx context.Context, req *domain.Schedule) (*domain.Schedule, error) {
	cp := *req
	cp.ID = "sched-1"
	f.createdSched = &cp
	return &cp, nil
}
func (f *fakeFleetRepo) ListSchedules(ctx context.Context, limit, offset int32, companyID string) ([]*domain.Schedule, error) {
	f.lastCompanyID = companyID
	return nil, nil
}
func (f *fakeFleetRepo) CreateSeatLayout(ctx context.Context, req *domain.SeatLayout) (*domain.SeatLayout, error) {
	return req, nil
}
func (f *fakeFleetRepo) ListBusSeats(ctx context.Context, busID string) ([]*domain.SeatLayout, error) {
	return nil, nil
}
func (f *fakeFleetRepo) GetMetrics(ctx context.Context, companyID string) (*domain.FleetMetrics, error) {
	return &domain.FleetMetrics{}, nil
}
func (f *fakeFleetRepo) GetSchedule(ctx context.Context, id string) (*domain.Schedule, error) {
	return nil, nil
}

func TestCreateSchedule_CompanyScoping(t *testing.T) {
	repo := &fakeFleetRepo{
		buses: map[string]*domain.Bus{
			"bus-A": {ID: "bus-A", OperatorName: "Selam Bus", CompanyID: "comp-A"},
			"bus-B": {ID: "bus-B", OperatorName: "Sky Bus", CompanyID: "comp-B"},
		},
		routes: map[string]*domain.Route{
			"route-A": {ID: "route-A", CompanyID: "comp-A"},
			"route-B": {ID: "route-B", CompanyID: "comp-B"},
		},
	}
	svc := NewFleetService(repo)

	t.Run("inherits company_id and operator_name from bus", func(t *testing.T) {
		sched, err := svc.CreateSchedule(context.Background(), &domain.Schedule{
			RouteID:       "route-A",
			BusID:         "bus-A",
			DepartureTime: time.Now(),
			ArrivalTime:   time.Now().Add(4 * time.Hour),
			Price:         500,
			Status:        "SCHEDULED",
			CompanyID:     "comp-A",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sched.CompanyID != "comp-A" || sched.OperatorName != "Selam Bus" {
			t.Fatalf("expected comp-A / Selam Bus, got %q / %q", sched.CompanyID, sched.OperatorName)
		}
	})

	t.Run("rejects when bus or route belongs to another company", func(t *testing.T) {
		_, err := svc.CreateSchedule(context.Background(), &domain.Schedule{
			RouteID:   "route-A",
			BusID:     "bus-B",
			CompanyID: "comp-A",
		})
		if !errors.Is(err, ErrCompanyMismatch) {
			t.Fatalf("expected ErrCompanyMismatch, got %v", err)
		}

		_, err = svc.CreateSchedule(context.Background(), &domain.Schedule{
			RouteID:   "route-B",
			BusID:     "bus-B",
			CompanyID: "comp-A",
		})
		if !errors.Is(err, ErrCompanyMismatch) {
			t.Fatalf("expected ErrCompanyMismatch for wrong caller company, got %v", err)
		}
	})

	t.Run("forwards company_id filter on list operations", func(t *testing.T) {
		_, _ = svc.ListBuses(context.Background(), 20, 0, "comp-A")
		if repo.lastCompanyID != "comp-A" {
			t.Fatalf("expected comp-A on ListBuses, got %q", repo.lastCompanyID)
		}
		_, _ = svc.ListRoutes(context.Background(), 20, 0, "comp-B")
		if repo.lastCompanyID != "comp-B" {
			t.Fatalf("expected comp-B on ListRoutes, got %q", repo.lastCompanyID)
		}
		_, _ = svc.ListSchedules(context.Background(), 20, 0, "comp-A")
		if repo.lastCompanyID != "comp-A" {
			t.Fatalf("expected comp-A on ListSchedules, got %q", repo.lastCompanyID)
		}
	})
}
