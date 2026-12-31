package handler

import (
	"encoding/json"
	"net/http"

	"github.com/biruk/bus-ticket/api-gateway/internal/middleware"
	pb "github.com/biruk/bus-ticket/api-gateway/internal/proto/fleet"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type FleetHandler struct {
	fleetClient pb.FleetServiceClient
}

func NewFleetHandler(fleetClient pb.FleetServiceClient) *FleetHandler {
	return &FleetHandler{fleetClient: fleetClient}
}

// --- Requests ---

type createBusRequest struct {
	PlateNumber  string `json:"plate_number"`
	OperatorName string `json:"operator_name"`
	Capacity     int32  `json:"capacity"`
}

type createRouteRequest struct {
	Origin                string `json:"origin"`
	Destination           string `json:"destination"`
	DistanceKm            int32  `json:"distance_km"`
	EstimatedDurationMins int32  `json:"estimated_duration_mins"`
}

type createScheduleRequest struct {
	RouteId       string  `json:"route_id"`
	BusId         string  `json:"bus_id"`
	DepartureTime string  `json:"departure_time"`
	ArrivalTime   string  `json:"arrival_time"`
	Price         float64 `json:"price"`
	Status        string  `json:"status"`
}

type createSeatLayoutRequest struct {
	SeatNumber string `json:"seat_number"`
	IsWindow   bool   `json:"is_window"`
	IsAisle    bool   `json:"is_aisle"`
}

// --- Handlers ---

func (h *FleetHandler) CreateBus(w http.ResponseWriter, r *http.Request) {
	var req createBusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	companyID, _ := r.Context().Value(middleware.CompanyIDKey).(string)

	resp, err := h.fleetClient.CreateBus(r.Context(), &pb.CreateBusRequest{
		PlateNumber:  req.PlateNumber,
		OperatorName: req.OperatorName,
		Capacity:     req.Capacity,
		CompanyId:    companyID,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusCreated, resp)
}

func (h *FleetHandler) ListBuses(w http.ResponseWriter, r *http.Request) {
	limit, offset := parseLimitOffset(r)
	companyID := r.URL.Query().Get("company_id")

	resp, err := h.fleetClient.ListBuses(r.Context(), &pb.ListBusesRequest{
		Limit:     limit,
		Offset:    offset,
		CompanyId: companyID,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

func (h *FleetHandler) CreateRoute(w http.ResponseWriter, r *http.Request) {
	var req createRouteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	companyID, _ := r.Context().Value(middleware.CompanyIDKey).(string)

	resp, err := h.fleetClient.CreateRoute(r.Context(), &pb.CreateRouteRequest{
		Origin:                req.Origin,
		Destination:           req.Destination,
		DistanceKm:            req.DistanceKm,
		EstimatedDurationMins: req.EstimatedDurationMins,
		CompanyId:             companyID,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusCreated, resp)
}

func (h *FleetHandler) ListRoutes(w http.ResponseWriter, r *http.Request) {
	limit, offset := parseLimitOffset(r)
	companyID := r.URL.Query().Get("company_id")

	resp, err := h.fleetClient.ListRoutes(r.Context(), &pb.ListRoutesRequest{
		Limit:     limit,
		Offset:    offset,
		CompanyId: companyID,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

func (h *FleetHandler) CreateSchedule(w http.ResponseWriter, r *http.Request) {
	var req createScheduleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	companyID, _ := r.Context().Value(middleware.CompanyIDKey).(string)
	if companyID == "00000000-0000-0000-0000-000000000000" {
		companyID = ""
	}

	resp, err := h.fleetClient.CreateSchedule(r.Context(), &pb.CreateScheduleRequest{
		RouteId:       req.RouteId,
		BusId:         req.BusId,
		DepartureTime: req.DepartureTime,
		ArrivalTime:   req.ArrivalTime,
		Price:         req.Price,
		Status:        req.Status,
		CompanyId:     companyID,
	})
	if err != nil {
		if status.Code(err) == codes.PermissionDenied {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": status.Convert(err).Message()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusCreated, resp)
}

func (h *FleetHandler) ListSchedules(w http.ResponseWriter, r *http.Request) {
	limit, offset := parseLimitOffset(r)
	companyID := r.URL.Query().Get("company_id")

	resp, err := h.fleetClient.ListSchedules(r.Context(), &pb.ListSchedulesRequest{
		Limit:     limit,
		Offset:    offset,
		CompanyId: companyID,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

func (h *FleetHandler) CreateSeatLayout(w http.ResponseWriter, r *http.Request) {
	busID := chi.URLParam(r, "bus_id")
	if busID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing bus_id"})
		return
	}

	var req createSeatLayoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	resp, err := h.fleetClient.CreateSeatLayout(r.Context(), &pb.CreateSeatLayoutRequest{
		BusId:      busID,
		SeatNumber: req.SeatNumber,
		IsWindow:   req.IsWindow,
		IsAisle:    req.IsAisle,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusCreated, resp)
}

func (h *FleetHandler) ListBusSeats(w http.ResponseWriter, r *http.Request) {
	busID := chi.URLParam(r, "bus_id")
	if busID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing bus_id"})
		return
	}

	resp, err := h.fleetClient.ListBusSeats(r.Context(), &pb.ListBusSeatsRequest{
		BusId: busID,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

func (h *FleetHandler) GetMetrics(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(middleware.RoleKey).(string)
	companyID, _ := r.Context().Value(middleware.CompanyIDKey).(string)
	if role == "ROLE_SUPER_ADMIN" || companyID == "00000000-0000-0000-0000-000000000000" {
		companyID = ""
	}

	resp, err := h.fleetClient.GetMetrics(r.Context(), &pb.GetMetricsRequest{
		CompanyId: companyID,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}
