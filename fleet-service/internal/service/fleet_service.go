package service

import (
	"context"
	"errors"

	"github.com/biruk/bus-ticket/fleet-service/internal/domain"
)

var ErrCompanyMismatch = errors.New("bus or route does not belong to caller company")

type fleetService struct {
	repo domain.FleetRepository
}

func NewFleetService(repo domain.FleetRepository) domain.FleetService {
	return &fleetService{
		repo: repo,
	}
}

func (s *fleetService) CreateBus(ctx context.Context, plate string, operator string, capacity int32, companyID string) (*domain.Bus, error) {
	return s.repo.CreateBus(ctx, plate, operator, capacity, companyID)
}

func (s *fleetService) ListBuses(ctx context.Context, limit, offset int32, companyID string) ([]*domain.Bus, error) {
	return s.repo.ListBuses(ctx, limit, offset, companyID)
}

func (s *fleetService) CreateRoute(ctx context.Context, req *domain.Route) (*domain.Route, error) {
	return s.repo.CreateRoute(ctx, req)
}

func (s *fleetService) ListRoutes(ctx context.Context, limit, offset int32, companyID string) ([]*domain.Route, error) {
	return s.repo.ListRoutes(ctx, limit, offset, companyID)
}

func (s *fleetService) CreateSchedule(ctx context.Context, req *domain.Schedule) (*domain.Schedule, error) {
	bus, err := s.repo.GetBus(ctx, req.BusID)
	if err != nil {
		return nil, err
	}
	route, err := s.repo.GetRoute(ctx, req.RouteID)
	if err != nil {
		return nil, err
	}
	if req.CompanyID != "" && (bus.CompanyID != req.CompanyID || route.CompanyID != req.CompanyID) {
		return nil, ErrCompanyMismatch
	}
	if bus.CompanyID != route.CompanyID {
		return nil, ErrCompanyMismatch
	}
	req.CompanyID = bus.CompanyID
	req.OperatorName = bus.OperatorName
	return s.repo.CreateSchedule(ctx, req)
}

func (s *fleetService) ListSchedules(ctx context.Context, limit, offset int32, companyID string) ([]*domain.Schedule, error) {
	return s.repo.ListSchedules(ctx, limit, offset, companyID)
}

func (s *fleetService) CreateSeatLayout(ctx context.Context, req *domain.SeatLayout) (*domain.SeatLayout, error) {
	return s.repo.CreateSeatLayout(ctx, req)
}

func (s *fleetService) ListBusSeats(ctx context.Context, busID string) ([]*domain.SeatLayout, error) {
	return s.repo.ListBusSeats(ctx, busID)
}

func (s *fleetService) GetMetrics(ctx context.Context, companyID string) (*domain.FleetMetrics, error) {
	return s.repo.GetMetrics(ctx, companyID)
}

func (s *fleetService) GetSchedule(ctx context.Context, id string) (*domain.Schedule, error) {
	return s.repo.GetSchedule(ctx, id)
}

func (s *fleetService) GetManifest(ctx context.Context, scheduleID string) ([]string, error) {
	return []string{}, nil
}
