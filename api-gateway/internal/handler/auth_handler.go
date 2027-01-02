package handler

import (
	"encoding/json"
	"net/http"

	"github.com/biruk/bus-ticket/api-gateway/internal/middleware"
	pb "github.com/biruk/bus-ticket/api-gateway/internal/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// AuthHandler holds the gRPC client for the Auth Service.
type AuthHandler struct {
	authClient pb.AuthServiceClient
}

// NewAuthHandler constructs an AuthHandler.
func NewAuthHandler(authClient pb.AuthServiceClient) *AuthHandler {
	return &AuthHandler{authClient: authClient}
}

// --- Request / Response DTOs ---

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	FullName    string `json:"full_name"`
	PhoneNumber string `json:"phone_number"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type verifyEmailRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

type resendVerificationRequest struct {
	Email string `json:"email"`
}

// --- Handlers ---

// Register handles POST /api/v1/auth/register
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	resp, err := h.authClient.Register(r.Context(), &pb.RegisterRequest{
		Email:       req.Email,
		Password:    req.Password,
		FullName:    req.FullName,
		PhoneNumber: req.PhoneNumber,
		Role:        pb.Role_ROLE_PASSENGER, // default role for self-registration
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusCreated, resp)
}

type createCompanyRequest struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

type createOperatorRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	FullName    string `json:"full_name"`
	PhoneNumber string `json:"phone_number"`
	CompanyID   string `json:"company_id"`
}

// CreateCompany handles POST /api/v1/auth/admin/companies (Super Admin only)
func (h *AuthHandler) CreateCompany(w http.ResponseWriter, r *http.Request) {
	var req createCompanyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.Name == "" || req.Code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name and code are required"})
		return
	}

	resp, err := h.authClient.CreateCompany(r.Context(), &pb.CreateCompanyRequest{
		Name: req.Name,
		Code: req.Code,
	})
	if err != nil {
		if status.Code(err) == codes.InvalidArgument {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": status.Convert(err).Message()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusCreated, resp)
}

// ListCompanies handles GET /api/v1/auth/admin/companies (Super Admin only)
func (h *AuthHandler) ListCompanies(w http.ResponseWriter, r *http.Request) {
	resp, err := h.authClient.ListCompanies(r.Context(), &pb.ListCompaniesRequest{})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

// CreateOperator handles POST /api/v1/auth/admin/operators (Super Admin only)
func (h *AuthHandler) CreateOperator(w http.ResponseWriter, r *http.Request) {
	var req createOperatorRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.CompanyID == "" || req.CompanyID == "00000000-0000-0000-0000-000000000000" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "company_id is required"})
		return
	}

	resp, err := h.authClient.Register(r.Context(), &pb.RegisterRequest{
		Email:       req.Email,
		Password:    req.Password,
		FullName:    req.FullName,
		PhoneNumber: req.PhoneNumber,
		Role:        pb.Role_ROLE_BUS_WORKER_ADMIN,
		CompanyId:   req.CompanyID,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusCreated, resp)
}

// ListOperators handles GET /api/v1/auth/admin/operators (Super Admin only)
func (h *AuthHandler) ListOperators(w http.ResponseWriter, r *http.Request) {
	resp, err := h.authClient.ListOperators(r.Context(), &pb.ListOperatorsRequest{})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

// CreateStaff handles POST /api/v1/auth/admin/staff (Operator Admin only)
func (h *AuthHandler) CreateStaff(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	// Extract company_id from the Operator Admin calling this endpoint
	companyID, _ := r.Context().Value(middleware.CompanyIDKey).(string)
	if companyID == "" || companyID == "00000000-0000-0000-0000-000000000000" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "operator admin must belong to a company"})
		return
	}

	resp, err := h.authClient.Register(r.Context(), &pb.RegisterRequest{
		Email:       req.Email,
		Password:    req.Password,
		FullName:    req.FullName,
		PhoneNumber: req.PhoneNumber,
		Role:        pb.Role_ROLE_STAFF,
		CompanyId:   companyID,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusCreated, resp)
}

// ListStaff handles GET /api/v1/auth/admin/staff
func (h *AuthHandler) ListStaff(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(middleware.RoleKey).(string)
	callerCompanyID, _ := r.Context().Value(middleware.CompanyIDKey).(string)

	targetCompanyID := ""
	if role == "ROLE_SUPER_ADMIN" {
		targetCompanyID = r.URL.Query().Get("company_id")
	} else {
		targetCompanyID = callerCompanyID
	}

	resp, err := h.authClient.ListStaff(r.Context(), &pb.ListStaffRequest{
		CompanyId: targetCompanyID,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

// Login handles POST /api/v1/auth/login
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	resp, err := h.authClient.Login(r.Context(), &pb.LoginRequest{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

func (h *AuthHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	resp, err := h.authClient.GetUser(r.Context(), &pb.GetUserRequest{UserId: userID})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

// VerifyEmail handles POST /api/v1/auth/verify-email
func (h *AuthHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req verifyEmailRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	resp, err := h.authClient.VerifyEmail(r.Context(), &pb.VerifyEmailRequest{
		Email: req.Email,
		Code:  req.Code,
	})
	if err != nil {
		switch status.Code(err) {
		case codes.InvalidArgument:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": status.Convert(err).Message()})
		case codes.NotFound:
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		case codes.ResourceExhausted:
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": status.Convert(err).Message()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}

// ResendVerification handles POST /api/v1/auth/resend-verification
func (h *AuthHandler) ResendVerification(w http.ResponseWriter, r *http.Request) {
	var req resendVerificationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	resp, err := h.authClient.ResendVerification(r.Context(), &pb.ResendVerificationRequest{
		Email: req.Email,
	})
	if err != nil {
		switch status.Code(err) {
		case codes.NotFound:
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		case codes.FailedPrecondition:
			writeJSON(w, http.StatusConflict, map[string]string{"error": status.Convert(err).Message()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return
	}

	writeProtoJSON(w, http.StatusOK, resp)
}


// writeJSON writes plain Go values (e.g. error maps) as JSON.
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// writeProtoJSON writes a Protobuf message as JSON using protojson,
// which serializes enum fields as their string names (e.g. "ROLE_PASSENGER")
// instead of integers.
var protoMarshaler = protojson.MarshalOptions{
	UseProtoNames:   true,  // use snake_case field names matching the .proto file
	EmitUnpopulated: false, // omit zero-value fields
}

func writeProtoJSON(w http.ResponseWriter, status int, msg proto.Message) {
	b, err := protoMarshaler.Marshal(msg)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to marshal response"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
