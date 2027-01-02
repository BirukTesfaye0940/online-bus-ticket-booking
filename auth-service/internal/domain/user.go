package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrUserNotFound            = errors.New("user not found")
	ErrCompanyNotFound         = errors.New("company not found")
	ErrInvalidVerificationCode = errors.New("invalid verification code")
	ErrVerificationCodeExpired = errors.New("verification code expired")
	ErrTooManyAttempts         = errors.New("too many verification attempts")
	ErrAlreadyVerified         = errors.New("email already verified")
)

type Role string

const (
	RolePassenger      Role = "ROLE_PASSENGER"
	RoleStaff          Role = "ROLE_STAFF"
	RoleBusWorkerAdmin Role = "ROLE_BUS_WORKER_ADMIN"
	RoleSuperAdmin     Role = "ROLE_SUPER_ADMIN"
)

type User struct {
	ID            uuid.UUID
	Email         string
	PasswordHash  string
	FullName      string
	PhoneNumber   string
	Role          Role
	CompanyID     uuid.UUID
	EmailVerified bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type VerificationCode struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	CodeHash  string
	ExpiresAt time.Time
	Attempts  int32
	UsedAt    *time.Time
	CreatedAt time.Time
}

type Company struct {
	ID        uuid.UUID
	Name      string
	Code      string
	Status    string
	CreatedAt time.Time
}

type CompanyRepository interface {
	CreateCompany(ctx context.Context, name, code string) (*Company, error)
	GetCompanyByID(ctx context.Context, id uuid.UUID) (*Company, error)
	ListCompanies(ctx context.Context) ([]*Company, error)
}

type UserRepository interface {
	CreateUser(ctx context.Context, user *User) (*User, error)
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*User, error)
	UpdateUser(ctx context.Context, user *User) (*User, error)
	DeleteUser(ctx context.Context, id uuid.UUID) error
	SetEmailVerified(ctx context.Context, id uuid.UUID, verified bool) (*User, error)
	ListStaff(ctx context.Context, companyID uuid.UUID) ([]*User, error)
	ListOperators(ctx context.Context) ([]*User, error)
}

type VerificationRepository interface {
	CreateVerificationCode(ctx context.Context, userID uuid.UUID, codeHash string, expiresAt time.Time) (*VerificationCode, error)
	GetLatestActiveCode(ctx context.Context, userID uuid.UUID) (*VerificationCode, error)
	IncrementAttempts(ctx context.Context, id uuid.UUID) (*VerificationCode, error)
	MarkCodeUsed(ctx context.Context, id uuid.UUID) error
	InvalidateUserCodes(ctx context.Context, userID uuid.UUID) error
}

type AuthService interface {
	Register(ctx context.Context, email, password, fullName, phoneNumber string, role Role, companyID uuid.UUID) (*User, string, error)
	Login(ctx context.Context, email, password string) (*User, string, error)
	ValidateToken(ctx context.Context, token string) (uuid.UUID, Role, uuid.UUID, error)
	GetUser(ctx context.Context, userID uuid.UUID) (*User, error)
	VerifyEmail(ctx context.Context, email, code string) (*User, error)
	ResendVerification(ctx context.Context, email string) (bool, string, error)
	CreateCompany(ctx context.Context, name, code string) (*Company, error)
	ListCompanies(ctx context.Context) ([]*Company, error)
	ListStaff(ctx context.Context, companyID uuid.UUID) ([]*User, error)
	ListOperators(ctx context.Context) ([]*User, error)
}
