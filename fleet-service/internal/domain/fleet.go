package domain

import (
	"context"
	"time"
)

type Bus struct {
	ID           string    `json:"id"`
	PlateNumber  string    `json:"plate_number"`
	OperatorName string    `json:"operator_name"`
	Capacity     int32     `json:"capacity"`
	CompanyID    string    `json:"company_id"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Route struct {
	ID                    string    `json:"id"`
	Origin                string    `json:"origin"`
	Destination           string    `json:"destination"`
	DistanceKm            int32     `json:"distance_km"`
	EstimatedDurationMins int32     `json:"estimated_duration_mins"`
	CompanyID             string    `json:"company_id"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

type Schedule struct {
	ID            string    `json:"id"`
	RouteID       string    `json:"route_id"`
	BusID         string    `json:"bus_id"`
	DepartureTime time.Time `json:"departure_time"`
	ArrivalTime   time.Time `json:"arrival_time"`
	Price         float64   `json:"price"`
	Status        string    `json:"status"`
	CompanyID     string    `json:"company_id"`
	OperatorName  string    `json:"operator_name"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type SeatLayout struct {
	ID         string    `json:"id"`
	BusID      string    `json:"bus_id"`
	SeatNumber string    `json:"seat_number"`
	IsWindow   bool      `json:"is_window"`
	IsAisle    bool      `json:"is_aisle"`
	CreatedAt  time.Time `json:"created_at"`
}

type FleetMetrics struct {
	TotalBuses      int32 `json:"total_buses"`
	TotalRoutes     int32 `json:"total_routes"`
	ActiveSchedules int32 `json:"active_schedules"`
}

type FleetRepository interface {
	CreateBus(ctx context.Context, plate string, operator string, capacity int32, companyID string) (*Bus, error)
	GetBus(ctx context.Context, id string) (*Bus, error)
	ListBuses(ctx context.Context, limit, offset int32, companyID string) ([]*Bus, error)
	
	CreateRoute(ctx context.Context, req *Route) (*Route, error)
	GetRoute(ctx context.Context, id string) (*Route, error)
	ListRoutes(ctx context.Context, limit, offset int32, companyID string) ([]*Route, error)

	CreateSchedule(ctx context.Context, req *Schedule) (*Schedule, error)
	ListSchedules(ctx context.Context, limit, offset int32, companyID string) ([]*Schedule, error)

	CreateSeatLayout(ctx context.Context, req *SeatLayout) (*SeatLayout, error)
	ListBusSeats(ctx context.Context, busID string) ([]*SeatLayout, error)
	
	GetMetrics(ctx context.Context, companyID string) (*FleetMetrics, error)
	GetSchedule(ctx context.Context, id string) (*Schedule, error)
}

type FleetService interface {
	CreateBus(ctx context.Context, plate string, operator string, capacity int32, companyID string) (*Bus, error)
	ListBuses(ctx context.Context, limit, offset int32, companyID string) ([]*Bus, error)
	
	CreateRoute(ctx context.Context, req *Route) (*Route, error)
	ListRoutes(ctx context.Context, limit, offset int32, companyID string) ([]*Route, error)

	CreateSchedule(ctx context.Context, req *Schedule) (*Schedule, error)
	ListSchedules(ctx context.Context, limit, offset int32, companyID string) ([]*Schedule, error)
	GetSchedule(ctx context.Context, id string) (*Schedule, error)

	CreateSeatLayout(ctx context.Context, req *SeatLayout) (*SeatLayout, error)
	ListBusSeats(ctx context.Context, busID string) ([]*SeatLayout, error)
	
	GetManifest(ctx context.Context, scheduleID string) ([]string, error) // simple placeholder
	GetMetrics(ctx context.Context, companyID string) (*FleetMetrics, error)
}
