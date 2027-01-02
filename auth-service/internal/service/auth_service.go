package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"strings"
	"time"

	"github.com/biruk/bus-ticket/auth-service/internal/domain"
	notifpb "github.com/biruk/bus-ticket/auth-service/internal/proto/notification"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	maxVerificationAttempts = 5
	notificationTimeout     = 2 * time.Second
)

type claims struct {
	jwt.RegisteredClaims
	UserID    uuid.UUID   `json:"user_id"`
	Role      domain.Role `json:"role"`
	CompanyID uuid.UUID   `json:"company_id"`
}

type authService struct {
	repo                domain.UserRepository
	companyRepo         domain.CompanyRepository
	verificationRepo    domain.VerificationRepository
	notifClient         notifpb.NotificationServiceClient
	jwtSecret           string
	tokenDuration       time.Duration
	verificationEnabled bool
	codeTTL             time.Duration
	now                 func() time.Time
}

func NewAuthService(repo domain.UserRepository, jwtSecret string, tokenDuration time.Duration) domain.AuthService {
	return &authService{
		repo:          repo,
		jwtSecret:     jwtSecret,
		tokenDuration: tokenDuration,
		codeTTL:       15 * time.Minute,
		now:           time.Now,
	}
}

// WithCompanyRepository configures company onboarding and lookup.
func WithCompanyRepository(svc domain.AuthService, companyRepo domain.CompanyRepository) domain.AuthService {
	if as, ok := svc.(*authService); ok {
		as.companyRepo = companyRepo
	}
	return svc
}

// WithEmailVerification configures 6-digit email verification with an on/off flag.
func WithEmailVerification(svc domain.AuthService, vRepo domain.VerificationRepository, notifClient notifpb.NotificationServiceClient, enabled bool, ttl time.Duration) domain.AuthService {
	if as, ok := svc.(*authService); ok {
		as.verificationRepo = vRepo
		as.notifClient = notifClient
		as.verificationEnabled = enabled
		if ttl > 0 {
			as.codeTTL = ttl
		}
	}
	return svc
}

func (s *authService) Register(ctx context.Context, email, password, fullName, phoneNumber string, role domain.Role, companyID uuid.UUID) (*domain.User, string, error) {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", fmt.Errorf("failed to hash password: %w", err)
	}

	user := &domain.User{
		Email:        email,
		PasswordHash: string(hashedPassword),
		FullName:     fullName,
		PhoneNumber:  phoneNumber,
		Role:         role,
		CompanyID:    companyID,
	}

	createdUser, err := s.repo.CreateUser(ctx, user)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create user: %w", err)
	}

	if !s.verificationEnabled {
		// Dev/testing flag off: skip sending email and treat account as verified.
		if verified, err := s.repo.SetEmailVerified(ctx, createdUser.ID, true); err == nil {
			createdUser = verified
		}
	} else {
		if err := s.issueAndSendVerificationCode(ctx, createdUser); err != nil {
			// Best-effort: never fail registration because notification-service is unavailable.
			log.Printf("warning: failed sending verification code to %s: %v", createdUser.Email, err)
		}
	}

	token, err := s.generateToken(createdUser)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate token: %w", err)
	}

	return createdUser, token, nil
}

func (s *authService) Login(ctx context.Context, email, password string) (*domain.User, string, error) {
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, "", fmt.Errorf("user not found: %w", err)
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password))
	if err != nil {
		return nil, "", errors.New("invalid credentials")
	}

	// Soft verification: unverified users can still log in; response exposes EmailVerified.
	token, err := s.generateToken(user)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate token: %w", err)
	}

	return user, token, nil
}

func (s *authService) ValidateToken(ctx context.Context, tokenString string) (uuid.UUID, domain.Role, uuid.UUID, error) {
	token, err := jwt.ParseWithClaims(tokenString, &claims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.jwtSecret), nil
	})

	if err != nil {
		return uuid.Nil, "", uuid.Nil, fmt.Errorf("invalid token: %w", err)
	}

	if c, ok := token.Claims.(*claims); ok && token.Valid {
		return c.UserID, c.Role, c.CompanyID, nil
	}

	return uuid.Nil, "", uuid.Nil, errors.New("invalid token claims")
}

func (s *authService) GetUser(ctx context.Context, userID uuid.UUID) (*domain.User, error) {
	return s.repo.GetUserByID(ctx, userID)
}

func (s *authService) CreateCompany(ctx context.Context, name, code string) (*domain.Company, error) {
	if s.companyRepo == nil {
		return nil, errors.New("company repository not configured")
	}
	name = strings.TrimSpace(name)
	code = strings.ToUpper(strings.TrimSpace(code))
	if name == "" || code == "" {
		return nil, errors.New("name and code are required")
	}
	return s.companyRepo.CreateCompany(ctx, name, code)
}

func (s *authService) ListCompanies(ctx context.Context) ([]*domain.Company, error) {
	if s.companyRepo == nil {
		return nil, errors.New("company repository not configured")
	}
	return s.companyRepo.ListCompanies(ctx)
}

func (s *authService) ListStaff(ctx context.Context, companyID uuid.UUID) ([]*domain.User, error) {
	return s.repo.ListStaff(ctx, companyID)
}

func (s *authService) ListOperators(ctx context.Context) ([]*domain.User, error) {
	return s.repo.ListOperators(ctx)
}

func (s *authService) VerifyEmail(ctx context.Context, email, code string) (*domain.User, error) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return nil, domain.ErrInvalidVerificationCode
	}

	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if user.EmailVerified {
		return user, nil
	}

	if s.verificationRepo == nil {
		return nil, errors.New("verification repository not configured")
	}

	vc, err := s.verificationRepo.GetLatestActiveCode(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if vc.Attempts >= maxVerificationAttempts {
		return nil, domain.ErrTooManyAttempts
	}
	if s.now().After(vc.ExpiresAt) {
		return nil, domain.ErrVerificationCodeExpired
	}

	gotHash := hashCode(code)
	if subtle.ConstantTimeCompare([]byte(gotHash), []byte(vc.CodeHash)) != 1 {
		updated, _ := s.verificationRepo.IncrementAttempts(ctx, vc.ID)
		if updated != nil && updated.Attempts >= maxVerificationAttempts {
			return nil, domain.ErrTooManyAttempts
		}
		return nil, domain.ErrInvalidVerificationCode
	}

	if err := s.verificationRepo.MarkCodeUsed(ctx, vc.ID); err != nil {
		return nil, err
	}
	return s.repo.SetEmailVerified(ctx, user.ID, true)
}

func (s *authService) ResendVerification(ctx context.Context, email string) (bool, string, error) {
	if !s.verificationEnabled {
		return false, "email verification is disabled", nil
	}

	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return false, "", err
	}
	if user.EmailVerified {
		return false, "", domain.ErrAlreadyVerified
	}

	if s.verificationRepo != nil {
		_ = s.verificationRepo.InvalidateUserCodes(ctx, user.ID)
	}
	if err := s.issueAndSendVerificationCode(ctx, user); err != nil {
		log.Printf("warning: failed resending verification code to %s: %v", user.Email, err)
		return false, "failed to queue verification email", err
	}
	return true, "verification code sent", nil
}

func (s *authService) issueAndSendVerificationCode(ctx context.Context, user *domain.User) error {
	if s.verificationRepo == nil {
		return nil
	}
	code, err := generateSixDigitCode()
	if err != nil {
		return err
	}
	expiresAt := s.now().Add(s.codeTTL)
	vc, err := s.verificationRepo.CreateVerificationCode(ctx, user.ID, hashCode(code), expiresAt)
	if err != nil {
		return err
	}

	if s.notifClient == nil {
		return nil
	}
	callCtx, cancel := context.WithTimeout(ctx, notificationTimeout)
	defer cancel()

	// Pass the 6-digit code ONLY in SensitiveCode so notification-service never saves it to history.
	_, err = s.notifClient.EnqueueNotification(callCtx, &notifpb.EnqueueNotificationRequest{
		UserId:         user.ID.String(),
		Channel:        notifpb.Channel_CHANNEL_EMAIL,
		Type:           notifpb.NotificationType_NOTIFICATION_TYPE_EMAIL_VERIFICATION,
		Recipient:      user.Email,
		IdempotencyKey: fmt.Sprintf("email_verify:%s", vc.ID.String()),
		Metadata: map[string]string{
			"passenger_name": user.FullName,
		},
		SensitiveCode: code,
	})
	return err
}

func (s *authService) generateToken(user *domain.User) (string, error) {
	c := claims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(s.now().Add(s.tokenDuration)),
			IssuedAt:  jwt.NewNumericDate(s.now()),
		},
		UserID:    user.ID,
		Role:      user.Role,
		CompanyID: user.CompanyID,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	return token.SignedString([]byte(s.jwtSecret))
}

func generateSixDigitCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func hashCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}
