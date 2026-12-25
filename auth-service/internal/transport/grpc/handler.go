package grpc

import (
	"context"
	"errors"

	"github.com/biruk/bus-ticket/auth-service/internal/domain"
	pb "github.com/biruk/bus-ticket/auth-service/proto"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type AuthHandler struct {
	pb.UnimplementedAuthServiceServer
	authService domain.AuthService
}

func NewAuthHandler(authService domain.AuthService) *AuthHandler {
	return &AuthHandler{
		authService: authService,
	}
}

func (h *AuthHandler) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	companyID, _ := uuid.Parse(req.CompanyId)
	user, _, err := h.authService.Register(ctx, req.Email, req.Password, req.FullName, req.PhoneNumber, domain.Role(req.Role.String()), companyID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to register user: %v", err)
	}

	return &pb.RegisterResponse{
		User: toProtoUser(user),
	}, nil
}

func (h *AuthHandler) Login(ctx context.Context, req *pb.LoginRequest) (*pb.LoginResponse, error) {
	user, token, err := h.authService.Login(ctx, req.Email, req.Password)
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "invalid credentials: %v", err)
	}

	return &pb.LoginResponse{
		AccessToken: token,
		User:        toProtoUser(user),
	}, nil
}

func (h *AuthHandler) ValidateToken(ctx context.Context, req *pb.ValidateTokenRequest) (*pb.ValidateTokenResponse, error) {
	userID, role, companyID, err := h.authService.ValidateToken(ctx, req.AccessToken)
	if err != nil {
		return &pb.ValidateTokenResponse{Valid: false}, nil
	}

	return &pb.ValidateTokenResponse{
		Valid:     true,
		UserId:    userID.String(),
		Role:      pb.Role(pb.Role_value[string(role)]),
		CompanyId: companyID.String(),
	}, nil
}

func (h *AuthHandler) GetUser(ctx context.Context, req *pb.GetUserRequest) (*pb.GetUserResponse, error) {
	uid, err := uuid.Parse(req.UserId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user_id")
	}
	user, err := h.authService.GetUser(ctx, uid)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		return nil, status.Errorf(codes.Internal, "failed to get user: %v", err)
	}
	return &pb.GetUserResponse{User: toProtoUser(user)}, nil
}

func (h *AuthHandler) VerifyEmail(ctx context.Context, req *pb.VerifyEmailRequest) (*pb.VerifyEmailResponse, error) {
	user, err := h.authService.VerifyEmail(ctx, req.Email, req.Code)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrUserNotFound):
			return nil, status.Error(codes.NotFound, "user not found")
		case errors.Is(err, domain.ErrInvalidVerificationCode), errors.Is(err, domain.ErrVerificationCodeExpired):
			return nil, status.Error(codes.InvalidArgument, err.Error())
		case errors.Is(err, domain.ErrTooManyAttempts):
			return nil, status.Error(codes.ResourceExhausted, err.Error())
		default:
			return nil, status.Errorf(codes.Internal, "verification failed: %v", err)
		}
	}
	return &pb.VerifyEmailResponse{Verified: true, User: toProtoUser(user)}, nil
}

func (h *AuthHandler) ResendVerification(ctx context.Context, req *pb.ResendVerificationRequest) (*pb.ResendVerificationResponse, error) {
	sent, msg, err := h.authService.ResendVerification(ctx, req.Email)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrUserNotFound):
			return nil, status.Error(codes.NotFound, "user not found")
		case errors.Is(err, domain.ErrAlreadyVerified):
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		default:
			return nil, status.Errorf(codes.Internal, "failed resending verification code: %v", err)
		}
	}
	return &pb.ResendVerificationResponse{Sent: sent, Message: msg}, nil
}

func toProtoUser(u *domain.User) *pb.User {
	return &pb.User{
		Id:            u.ID.String(),
		Email:         u.Email,
		FullName:      u.FullName,
		PhoneNumber:   u.PhoneNumber,
		Role:          pb.Role(pb.Role_value[string(u.Role)]),
		CompanyId:     u.CompanyID.String(),
		CreatedAt:     u.CreatedAt.String(),
		UpdatedAt:     u.UpdatedAt.String(),
		EmailVerified: u.EmailVerified,
	}
}
