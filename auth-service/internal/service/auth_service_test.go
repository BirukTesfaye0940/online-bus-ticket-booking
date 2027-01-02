package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/biruk/bus-ticket/auth-service/internal/domain"
	notifpb "github.com/biruk/bus-ticket/auth-service/internal/proto/notification"
	"github.com/google/uuid"
	"google.golang.org/grpc"
)

type fakeUserRepo struct {
	users map[string]*domain.User
	byID  map[uuid.UUID]*domain.User
}

func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{users: map[string]*domain.User{}, byID: map[uuid.UUID]*domain.User{}}
}

func (f *fakeUserRepo) CreateUser(ctx context.Context, u *domain.User) (*domain.User, error) {
	cp := *u
	cp.ID = uuid.New()
	f.users[cp.Email] = &cp
	f.byID[cp.ID] = &cp
	return &cp, nil
}

func (f *fakeUserRepo) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	if u, ok := f.users[email]; ok {
		return u, nil
	}
	return nil, domain.ErrUserNotFound
}

func (f *fakeUserRepo) GetUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	if u, ok := f.byID[id]; ok {
		return u, nil
	}
	return nil, domain.ErrUserNotFound
}

func (f *fakeUserRepo) UpdateUser(ctx context.Context, u *domain.User) (*domain.User, error) {
	return u, nil
}

func (f *fakeUserRepo) DeleteUser(ctx context.Context, id uuid.UUID) error {
	return nil
}

func (f *fakeUserRepo) SetEmailVerified(ctx context.Context, id uuid.UUID, verified bool) (*domain.User, error) {
	u, ok := f.byID[id]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	u.EmailVerified = verified
	return u, nil
}

func (f *fakeUserRepo) ListStaff(ctx context.Context, companyID uuid.UUID) ([]*domain.User, error) {
	var out []*domain.User
	for _, u := range f.byID {
		if u.Role != domain.RoleStaff {
			continue
		}
		if companyID != uuid.Nil && u.CompanyID != companyID {
			continue
		}
		out = append(out, u)
	}
	return out, nil
}

func (f *fakeUserRepo) ListOperators(ctx context.Context) ([]*domain.User, error) {
	var out []*domain.User
	for _, u := range f.byID {
		if u.Role == domain.RoleBusWorkerAdmin {
			out = append(out, u)
		}
	}
	return out, nil
}

type fakeVerificationRepo struct {
	codes       []*domain.VerificationCode
	invalidated bool
}

func (f *fakeVerificationRepo) CreateVerificationCode(ctx context.Context, userID uuid.UUID, codeHash string, expiresAt time.Time) (*domain.VerificationCode, error) {
	vc := &domain.VerificationCode{
		ID:        uuid.New(),
		UserID:    userID,
		CodeHash:  codeHash,
		ExpiresAt: expiresAt,
	}
	f.codes = append(f.codes, vc)
	return vc, nil
}

func (f *fakeVerificationRepo) GetLatestActiveCode(ctx context.Context, userID uuid.UUID) (*domain.VerificationCode, error) {
	for i := len(f.codes) - 1; i >= 0; i-- {
		if f.codes[i].UserID == userID && f.codes[i].UsedAt == nil {
			return f.codes[i], nil
		}
	}
	return nil, domain.ErrInvalidVerificationCode
}

func (f *fakeVerificationRepo) IncrementAttempts(ctx context.Context, id uuid.UUID) (*domain.VerificationCode, error) {
	for _, c := range f.codes {
		if c.ID == id {
			c.Attempts++
			return c, nil
		}
	}
	return nil, domain.ErrInvalidVerificationCode
}

func (f *fakeVerificationRepo) MarkCodeUsed(ctx context.Context, id uuid.UUID) error {
	now := time.Now()
	for _, c := range f.codes {
		if c.ID == id {
			c.UsedAt = &now
			return nil
		}
	}
	return nil
}

func (f *fakeVerificationRepo) InvalidateUserCodes(ctx context.Context, userID uuid.UUID) error {
	f.invalidated = true
	now := time.Now()
	for _, c := range f.codes {
		if c.UserID == userID && c.UsedAt == nil {
			c.UsedAt = &now
		}
	}
	return nil
}

type fakeNotifClient struct {
	notifpb.NotificationServiceClient
	enqueued []*notifpb.EnqueueNotificationRequest
	err      error
}

func (f *fakeNotifClient) EnqueueNotification(ctx context.Context, in *notifpb.EnqueueNotificationRequest, opts ...grpc.CallOption) (*notifpb.EnqueueNotificationResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.enqueued = append(f.enqueued, in)
	return &notifpb.EnqueueNotificationResponse{Accepted: true}, nil
}

func TestEmailVerification_EnabledFlowAndSoftLogin(t *testing.T) {
	uRepo := newFakeUserRepo()
	vRepo := &fakeVerificationRepo{}
	notif := &fakeNotifClient{}

	svc := WithEmailVerification(NewAuthService(uRepo, "secret", time.Hour), vRepo, notif, true, 15*time.Minute)

	user, _, err := svc.Register(context.Background(), "y@example.com", "pass1234", "Yonas", "+251911000000", domain.RolePassenger, uuid.Nil)
	if err != nil {
		t.Fatalf("unexpected register error: %v", err)
	}
	if user.EmailVerified {
		t.Fatal("expected new user to start unverified when flag is enabled")
	}
	if len(notif.enqueued) != 1 {
		t.Fatalf("expected 1 verification email enqueued, got %d", len(notif.enqueued))
	}
	req := notif.enqueued[0]
	if len(req.SensitiveCode) != 6 {
		t.Fatalf("expected 6-digit SensitiveCode, got %q", req.SensitiveCode)
	}
	if _, leaked := req.Metadata["code"]; leaked {
		t.Fatal("verification code must not be placed in metadata")
	}

	// Soft verification: unverified user can still log in.
	loggedIn, token, err := svc.Login(context.Background(), "y@example.com", "pass1234")
	if err != nil || token == "" || loggedIn.EmailVerified {
		t.Fatalf("expected soft login to succeed for unverified user: user=%+v err=%v", loggedIn, err)
	}

	// Wrong code increments attempts and rejects.
	if _, err := svc.VerifyEmail(context.Background(), "y@example.com", "000000"); !errors.Is(err, domain.ErrInvalidVerificationCode) && !errors.Is(err, domain.ErrTooManyAttempts) {
		t.Fatalf("expected ErrInvalidVerificationCode, got %v", err)
	}

	// Valid code verifies email.
	verified, err := svc.VerifyEmail(context.Background(), "y@example.com", req.SensitiveCode)
	if err != nil || !verified.EmailVerified {
		t.Fatalf("expected verification to succeed, got verified=%+v err=%v", verified, err)
	}

	// Resend rejects already verified.
	if _, _, err := svc.ResendVerification(context.Background(), "y@example.com"); !errors.Is(err, domain.ErrAlreadyVerified) {
		t.Fatalf("expected ErrAlreadyVerified, got %v", err)
	}
}

func TestEmailVerification_DisabledFlagSkipsEmailAndMarksVerified(t *testing.T) {
	uRepo := newFakeUserRepo()
	vRepo := &fakeVerificationRepo{}
	notif := &fakeNotifClient{}

	svc := WithEmailVerification(NewAuthService(uRepo, "secret", time.Hour), vRepo, notif, false, 15*time.Minute)

	user, _, err := svc.Register(context.Background(), "dev@example.com", "pass1234", "Dev", "+251911000000", domain.RolePassenger, uuid.Nil)
	if err != nil {
		t.Fatalf("unexpected register error: %v", err)
	}
	if !user.EmailVerified {
		t.Fatal("expected user to be marked verified when EMAIL_VERIFICATION_ENABLED=false")
	}
	if len(notif.enqueued) != 0 || len(vRepo.codes) != 0 {
		t.Fatal("expected no code or email when verification flag is disabled")
	}

	sent, msg, err := svc.ResendVerification(context.Background(), "dev@example.com")
	if err != nil || sent || msg == "" {
		t.Fatalf("expected resend disabled response, got sent=%v msg=%q err=%v", sent, msg, err)
	}
}

func TestEmailVerification_ExpiredAndResendAndMaxAttempts(t *testing.T) {
	uRepo := newFakeUserRepo()
	vRepo := &fakeVerificationRepo{}
	notif := &fakeNotifClient{}

	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	base := NewAuthService(uRepo, "secret", time.Hour).(*authService)
	base.now = func() time.Time { return now }
	svc := WithEmailVerification(base, vRepo, notif, true, 15*time.Minute)

	_, _, _ = svc.Register(context.Background(), "exp@example.com", "pass1234", "Exp", "+251911000000", domain.RolePassenger, uuid.Nil)
	oldCode := notif.enqueued[0].SensitiveCode

	// Advance clock past TTL.
	now = now.Add(20 * time.Minute)
	if _, err := svc.VerifyEmail(context.Background(), "exp@example.com", oldCode); !errors.Is(err, domain.ErrVerificationCodeExpired) {
		t.Fatalf("expected ErrVerificationCodeExpired, got %v", err)
	}

	// Resend invalidates old code and issues a new one.
	sent, _, err := svc.ResendVerification(context.Background(), "exp@example.com")
	if err != nil || !sent || !vRepo.invalidated {
		t.Fatalf("expected resend to succeed and invalidate old codes: sent=%v inv=%v err=%v", sent, vRepo.invalidated, err)
	}
	newCode := notif.enqueued[1].SensitiveCode

	// Exhaust attempts.
	wrongCode := "999999"
	if newCode == wrongCode {
		wrongCode = "888888"
	}
	var lastErr error
	for range 5 {
		_, lastErr = svc.VerifyEmail(context.Background(), "exp@example.com", wrongCode)
	}
	if !errors.Is(lastErr, domain.ErrTooManyAttempts) {
		t.Fatalf("expected ErrTooManyAttempts after 5 wrong tries, got %v", lastErr)
	}
}

type fakeCompanyRepo struct {
	companies []*domain.Company
}

func (f *fakeCompanyRepo) CreateCompany(ctx context.Context, name, code string) (*domain.Company, error) {
	c := &domain.Company{ID: uuid.New(), Name: name, Code: code, Status: "ACTIVE", CreatedAt: time.Now()}
	f.companies = append(f.companies, c)
	return c, nil
}
func (f *fakeCompanyRepo) GetCompanyByID(ctx context.Context, id uuid.UUID) (*domain.Company, error) {
	for _, c := range f.companies {
		if c.ID == id {
			return c, nil
		}
	}
	return nil, domain.ErrCompanyNotFound
}
func (f *fakeCompanyRepo) ListCompanies(ctx context.Context) ([]*domain.Company, error) {
	return f.companies, nil
}

func TestCompanyOnboardingAndStaffScoping(t *testing.T) {
	uRepo := newFakeUserRepo()
	cRepo := &fakeCompanyRepo{}
	svc := WithCompanyRepository(NewAuthService(uRepo, "secret", time.Hour), cRepo)

	compA, err := svc.CreateCompany(context.Background(), "Selam Bus", "selam")
	if err != nil || compA.Code != "SELAM" {
		t.Fatalf("expected uppercased SELAM company, got %+v err=%v", compA, err)
	}
	compB, err := svc.CreateCompany(context.Background(), "Sky Bus", "SKY")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	allComps, err := svc.ListCompanies(context.Background())
	if err != nil || len(allComps) != 2 {
		t.Fatalf("expected 2 companies, got %d err=%v", len(allComps), err)
	}

	_, _, _ = svc.Register(context.Background(), "s1@selam.com", "pass1234", "Staff A1", "+251911000001", domain.RoleStaff, compA.ID)
	_, _, _ = svc.Register(context.Background(), "s2@sky.com", "pass1234", "Staff B1", "+251911000002", domain.RoleStaff, compB.ID)
	_, _, _ = svc.Register(context.Background(), "admin@selam.com", "pass1234", "Admin A", "+251911000003", domain.RoleBusWorkerAdmin, compA.ID)

	staffA, err := svc.ListStaff(context.Background(), compA.ID)
	if err != nil || len(staffA) != 1 || staffA[0].Email != "s1@selam.com" {
		t.Fatalf("expected only Staff A1 for compA, got %+v err=%v", staffA, err)
	}

	allStaff, err := svc.ListStaff(context.Background(), uuid.Nil)
	if err != nil || len(allStaff) != 2 {
		t.Fatalf("expected 2 total staff for Super Admin, got %d err=%v", len(allStaff), err)
	}

	operators, err := svc.ListOperators(context.Background())
	if err != nil || len(operators) != 1 || operators[0].Email != "admin@selam.com" || operators[0].CompanyID != compA.ID {
		t.Fatalf("expected only Admin A in ListOperators, got %+v err=%v", operators, err)
	}
}
