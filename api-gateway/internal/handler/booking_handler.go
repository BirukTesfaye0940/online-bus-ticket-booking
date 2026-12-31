package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/biruk/bus-ticket/api-gateway/internal/middleware"
	pb "github.com/biruk/bus-ticket/api-gateway/internal/proto/booking"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type BookingHandler struct {
	bookingClient pb.BookingServiceClient
}

func NewBookingHandler(bc pb.BookingServiceClient) *BookingHandler {
	return &BookingHandler{bookingClient: bc}
}

type initiateBookingRequest struct {
	ScheduleId string  `json:"schedule_id"`
	SeatNumber string  `json:"seat_number"`
	Price      float64 `json:"price"`
}

type initiateBatchBookingRequest struct {
	ScheduleId  string   `json:"schedule_id"`
	SeatNumbers []string `json:"seat_numbers"`
	Price       float64  `json:"price"`
}

type boardPassengerRequest struct {
	BookingId string `json:"booking_id"`
}

type proxyBookingRequest struct {
	ScheduleId     string  `json:"schedule_id"`
	SeatNumber     string  `json:"seat_number"`
	PassengerName  string  `json:"passenger_name"`
	PassengerPhone string  `json:"passenger_phone"`
	Price          float64 `json:"price"`
}

func (h *BookingHandler) InitiateBooking(w http.ResponseWriter, r *http.Request) {
	var req initiateBookingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	userID, _ := r.Context().Value(middleware.UserIDKey).(string)

	resp, err := h.bookingClient.InitiateBooking(r.Context(), &pb.InitiateBookingRequest{
		UserId:     userID,
		ScheduleId: req.ScheduleId,
		SeatNumber: req.SeatNumber,
		Price:      req.Price,
		CompanyId:  "", // Self-service passenger
	})

	if err != nil {
		switch status.Code(err) {
		case codes.AlreadyExists:
			writeJSON(w, http.StatusConflict, map[string]string{"error": status.Convert(err).Message()})
		case codes.InvalidArgument:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": status.Convert(err).Message()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": status.Convert(err).Message()})
		}
		return
	}

	writeProtoJSON(w, http.StatusCreated, resp)
}

func (h *BookingHandler) InitiateBatchBooking(w http.ResponseWriter, r *http.Request) {
	var req initiateBatchBookingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	userID, _ := r.Context().Value(middleware.UserIDKey).(string)

	resp, err := h.bookingClient.InitiateBatchBooking(r.Context(), &pb.InitiateBatchBookingRequest{
		UserId:      userID,
		ScheduleId:  req.ScheduleId,
		SeatNumbers: req.SeatNumbers,
		Price:       req.Price,
		CompanyId:   "",
	})
	if err != nil {
		switch status.Code(err) {
		case codes.AlreadyExists:
			writeJSON(w, http.StatusConflict, map[string]string{"error": status.Convert(err).Message()})
		case codes.InvalidArgument:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": status.Convert(err).Message()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": status.Convert(err).Message()})
		}
		return
	}

	writeProtoJSON(w, http.StatusCreated, resp)
}

func (h *BookingHandler) ListTakenSeats(w http.ResponseWriter, r *http.Request) {
	scheduleID := chi.URLParam(r, "schedule_id")
	if scheduleID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing schedule_id"})
		return
	}

	resp, err := h.bookingClient.ListTakenSeats(r.Context(), &pb.ListTakenSeatsRequest{
		ScheduleId: scheduleID,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

func (h *BookingHandler) GetMetrics(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(middleware.RoleKey).(string)
	companyID, _ := r.Context().Value(middleware.CompanyIDKey).(string)
	if role == "ROLE_SUPER_ADMIN" || companyID == "00000000-0000-0000-0000-000000000000" {
		companyID = ""
	}

	resp, err := h.bookingClient.GetMetrics(r.Context(), &pb.GetMetricsRequest{
		CompanyId: companyID,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

func (h *BookingHandler) CancelBooking(w http.ResponseWriter, r *http.Request) {
	bookingID := chi.URLParam(r, "id")
	if bookingID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing booking id"})
		return
	}

	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	role, _ := r.Context().Value(middleware.RoleKey).(string)
	companyID, _ := r.Context().Value(middleware.CompanyIDKey).(string)

	resp, err := h.bookingClient.CancelBooking(r.Context(), &pb.CancelBookingRequest{
		BookingId: bookingID,
		UserId:    userID,
		Role:      role,
		CompanyId: companyID,
	})
	if err != nil {
		switch status.Code(err) {
		case codes.NotFound:
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "booking not found"})
		case codes.PermissionDenied:
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "not authorized to cancel this booking"})
		case codes.FailedPrecondition:
			writeJSON(w, http.StatusConflict, map[string]string{"error": status.Convert(err).Message()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

func (h *BookingHandler) ListBookings(w http.ResponseWriter, r *http.Request) {
	limitStr := r.URL.Query().Get("limit")
	offsetStr := r.URL.Query().Get("offset")
	
	limit, _ := strconv.Atoi(limitStr)
	offset, _ := strconv.Atoi(offsetStr)
	if limit <= 0 {
		limit = 10
	}

	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required"})
		return
	}

	resp, err := h.bookingClient.ListUserBookings(r.Context(), &pb.ListUserBookingsRequest{
		UserId: userID,
		Limit:  int32(limit),
		Offset: int32(offset),
	})

	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

func (h *BookingHandler) BoardPassenger(w http.ResponseWriter, r *http.Request) {
	var req boardPassengerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	staffID, _ := r.Context().Value(middleware.UserIDKey).(string)
	role, _ := r.Context().Value(middleware.RoleKey).(string)
	companyID, _ := r.Context().Value(middleware.CompanyIDKey).(string)

	resp, err := h.bookingClient.BoardPassenger(r.Context(), &pb.BoardPassengerRequest{
		BookingId:       req.BookingId,
		StaffId:         staffID,
		CallerCompanyId: companyID,
		Role:            role,
	})
	if err != nil {
		switch status.Code(err) {
		case codes.PermissionDenied:
			writeJSON(w, http.StatusForbidden, map[string]string{"error": status.Convert(err).Message()})
		case codes.NotFound:
			writeJSON(w, http.StatusNotFound, map[string]string{"error": status.Convert(err).Message()})
		case codes.FailedPrecondition:
			writeJSON(w, http.StatusConflict, map[string]string{"error": status.Convert(err).Message()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

func (h *BookingHandler) ProxyBooking(w http.ResponseWriter, r *http.Request) {
	var req proxyBookingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	staffID, _ := r.Context().Value(middleware.UserIDKey).(string)
	role, _ := r.Context().Value(middleware.RoleKey).(string)
	companyID, _ := r.Context().Value(middleware.CompanyIDKey).(string)

	resp, err := h.bookingClient.ProxyBooking(r.Context(), &pb.ProxyBookingRequest{
		ScheduleId:     req.ScheduleId,
		SeatNumber:     req.SeatNumber,
		PassengerName:  req.PassengerName,
		PassengerPhone: req.PassengerPhone,
		StaffId:        staffID,
		Price:          req.Price,
		CompanyId:      companyID,
		Role:           role,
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

func (h *BookingHandler) GetManifest(w http.ResponseWriter, r *http.Request) {
	scheduleID := chi.URLParam(r, "schedule_id")
	if scheduleID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing schedule_id"})
		return
	}

	role, _ := r.Context().Value(middleware.RoleKey).(string)
	companyID, _ := r.Context().Value(middleware.CompanyIDKey).(string)

	resp, err := h.bookingClient.GetBoardingManifest(r.Context(), &pb.GetBoardingManifestRequest{
		ScheduleId:      scheduleID,
		CallerCompanyId: companyID,
		Role:            role,
	})
	if err != nil {
		if status.Code(err) == codes.PermissionDenied {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": status.Convert(err).Message()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}
