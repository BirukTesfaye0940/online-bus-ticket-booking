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
