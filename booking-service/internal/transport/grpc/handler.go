package grpc_transport

import (
	"context"
	"errors"

	"github.com/biruk/bus-ticket/booking-service/internal/domain"
	pb "github.com/biruk/bus-ticket/booking-service/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type BookingHandler struct {
	pb.UnimplementedBookingServiceServer
	service domain.BookingService
}

func NewBookingHandler(service domain.BookingService) *BookingHandler {
	return &BookingHandler{service: service}
}

func (h *BookingHandler) InitiateBooking(ctx context.Context, req *pb.InitiateBookingRequest) (*pb.BookingResponse, error) {
	b, secret, err := h.service.InitiateBooking(ctx, req.UserId, req.ScheduleId, req.CompanyId, req.SeatNumber, req.Price)
	if err != nil {
		if errors.Is(err, domain.ErrSeatTaken) {
			return nil, status.Errorf(codes.AlreadyExists, "%v", err)
		}
		if errors.Is(err, domain.ErrPriceMismatch) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "booking failed: %v", err)
	}

	res := toProtoBooking(b)
	res.ClientSecret = secret
	return res, nil
}

func (h *BookingHandler) InitiateBatchBooking(ctx context.Context, req *pb.InitiateBatchBookingRequest) (*pb.InitiateBatchBookingResponse, error) {
	result, err := h.service.InitiateBatchBooking(ctx, req.UserId, req.ScheduleId, req.CompanyId, req.SeatNumbers, req.Price)
	if err != nil {
		if errors.Is(err, domain.ErrSeatTaken) {
			return nil, status.Errorf(codes.AlreadyExists, "%v", err)
		}
		if errors.Is(err, domain.ErrPriceMismatch) || errors.Is(err, domain.ErrInvalidSeatSelection) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "batch booking failed: %v", err)
	}

	protoBookings := make([]*pb.BookingResponse, len(result.Bookings))
	for i, b := range result.Bookings {
		protoBookings[i] = toProtoBooking(b)
	}

	return &pb.InitiateBatchBookingResponse{
		GroupId:      result.GroupID,
		Bookings:     protoBookings,
		TotalPrice:   result.TotalPrice,
		ClientSecret: result.ClientSecret,
	}, nil
}

func (h *BookingHandler) GetBooking(ctx context.Context, req *pb.GetBookingRequest) (*pb.BookingResponse, error) {
	b, err := h.service.GetBooking(ctx, req.BookingId)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "booking not found: %v", err)
	}

	return toProtoBooking(b), nil
}

func (h *BookingHandler) ConfirmBooking(ctx context.Context, req *pb.ConfirmBookingRequest) (*pb.BookingResponse, error) {
	b, err := h.service.ConfirmBooking(ctx, req.BookingId, req.UserId)
	if err != nil {
		if errors.Is(err, domain.ErrBookingNotFound) {
			return nil, status.Errorf(codes.NotFound, "booking not found: %v", err)
		}
		if errors.Is(err, domain.ErrBookingNotConfirmable) {
			return nil, status.Errorf(codes.FailedPrecondition, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "confirmation failed: %v", err)
	}

	return toProtoBooking(b), nil
}

func (h *BookingHandler) CancelBooking(ctx context.Context, req *pb.CancelBookingRequest) (*pb.BookingResponse, error) {
	b, err := h.service.CancelBooking(ctx, req.BookingId, req.UserId, req.Role, req.CompanyId)
	if err != nil {
		if errors.Is(err, domain.ErrBookingNotFound) {
			return nil, status.Errorf(codes.NotFound, "booking not found: %v", err)
		}
		if errors.Is(err, domain.ErrForbidden) {
			return nil, status.Errorf(codes.PermissionDenied, "not authorized to cancel this booking")
		}
		if errors.Is(err, domain.ErrBookingNotCancellable) {
			return nil, status.Errorf(codes.FailedPrecondition, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "cancellation failed: %v", err)
	}

	return toProtoBooking(b), nil
}

func (h *BookingHandler) BoardPassenger(ctx context.Context, req *pb.BoardPassengerRequest) (*pb.BookingResponse, error) {
	b, err := h.service.BoardPassenger(ctx, req.BookingId, req.StaffId, req.CallerCompanyId, req.Role)
	if err != nil {
		if errors.Is(err, domain.ErrBookingNotFound) {
			return nil, status.Errorf(codes.NotFound, "booking not found: %v", err)
		}
		if errors.Is(err, domain.ErrForbidden) {
			return nil, status.Errorf(codes.PermissionDenied, "not authorized to board passenger for another company")
		}
		if errors.Is(err, domain.ErrBookingNotBoardable) {
			return nil, status.Errorf(codes.FailedPrecondition, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "boarding failed: %v", err)
	}

	return toProtoBooking(b), nil
}

func (h *BookingHandler) ProxyBooking(ctx context.Context, req *pb.ProxyBookingRequest) (*pb.BookingResponse, error) {
	b, err := h.service.ProxyBooking(ctx, req.ScheduleId, req.CompanyId, req.SeatNumber, req.PassengerName, req.PassengerPhone, req.StaffId, req.Price, req.Role)
	if err != nil {
		if errors.Is(err, domain.ErrForbidden) {
			return nil, status.Errorf(codes.PermissionDenied, "not authorized to issue proxy ticket for another company")
		}
		return nil, status.Errorf(codes.Internal, "proxy booking failed: %v", err)
	}

	return toProtoBooking(b), nil
}

func (h *BookingHandler) ListUserBookings(ctx context.Context, req *pb.ListUserBookingsRequest) (*pb.ListBookingsResponse, error) {
	bookings, err := h.service.ListUserBookings(ctx, req.UserId, req.Limit, req.Offset)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "query failed: %v", err)
	}

	var res []*pb.BookingResponse
	for _, b := range bookings {
		res = append(res, toProtoBooking(b))
	}

	return &pb.ListBookingsResponse{Bookings: res}, nil
}

func (h *BookingHandler) GetBoardingManifest(ctx context.Context, req *pb.GetBoardingManifestRequest) (*pb.GetBoardingManifestResponse, error) {
	bookings, err := h.service.GetBoardingManifest(ctx, req.ScheduleId, req.CallerCompanyId, req.Role)
	if err != nil {
		if errors.Is(err, domain.ErrForbidden) {
			return nil, status.Errorf(codes.PermissionDenied, "not authorized to view manifest for another company")
		}
		return nil, status.Errorf(codes.Internal, "manifest failed: %v", err)
	}

	var passengers []*pb.PassengerInfo
	for _, b := range bookings {
		passengers = append(passengers, &pb.PassengerInfo{
			BookingId:  b.ID,
			Name:       b.PassengerName,
			SeatNumber: b.SeatNumber,
			Status:     b.Status,
		})
	}

	return &pb.GetBoardingManifestResponse{
		ScheduleId: req.ScheduleId,
		Passengers: passengers,
	}, nil
}

func (h *BookingHandler) ListTakenSeats(ctx context.Context, req *pb.ListTakenSeatsRequest) (*pb.ListTakenSeatsResponse, error) {
	seats, err := h.service.ListTakenSeats(ctx, req.ScheduleId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list taken seats: %v", err)
	}
	return &pb.ListTakenSeatsResponse{
		ScheduleId:  req.ScheduleId,
		SeatNumbers: seats,
	}, nil
}

func (h *BookingHandler) GetMetrics(ctx context.Context, req *pb.GetMetricsRequest) (*pb.BookingMetricsResponse, error) {
	m, err := h.service.GetMetrics(ctx, req.CompanyId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "metrics failed: %v", err)
	}

	return &pb.BookingMetricsResponse{
		TotalRevenue:      m.TotalRevenue,
		TotalBookings:     m.TotalBookings,
		ConfirmedBookings: m.ConfirmedBookings,
		BoardedPassengers: m.BoardedPassengers,
	}, nil
}

func toProtoBooking(b *domain.Booking) *pb.BookingResponse {
	resp := &pb.BookingResponse{
		Id:         b.ID,
		UserId:     b.UserID,
		ScheduleId: b.ScheduleID,
		SeatNumber: b.SeatNumber,
		Status:     b.Status,
		Price:      b.Price,
		CreatedAt:  b.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		GroupId:    b.GroupID,
	}
	if len(b.BoardedBookings) > 0 {
		resp.BoardedBookings = make([]*pb.BookingResponse, 0, len(b.BoardedBookings))
		for _, item := range b.BoardedBookings {
			resp.BoardedBookings = append(resp.BoardedBookings, toProtoBooking(item))
		}
	}
	return resp
}
