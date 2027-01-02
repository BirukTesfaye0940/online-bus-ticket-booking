package repository

import (
	"context"
	"errors"
	"time"

	"github.com/biruk/bus-ticket/auth-service/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type userRepository struct {
	queries *Queries
}

func NewUserRepository(queries *Queries) domain.UserRepository {
	return &userRepository{
		queries: queries,
	}
}

func (r *userRepository) CreateUser(ctx context.Context, u *domain.User) (*domain.User, error) {
	params := CreateUserParams{
		Email:        u.Email,
		PasswordHash: u.PasswordHash,
		FullName:     u.FullName,
		PhoneNumber:  u.PhoneNumber,
		Role:         string(u.Role),
		CompanyID:    pgtype.UUID{Bytes: u.CompanyID, Valid: u.CompanyID != uuid.Nil},
	}

	user, err := r.queries.CreateUser(ctx, params)
	if err != nil {
		return nil, err
	}

	return toDomainUser(user), nil
}

func (r *userRepository) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	user, err := r.queries.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}

	return toDomainUser(user), nil
}

func (r *userRepository) GetUserByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	user, err := r.queries.GetUserByID(ctx, pgtype.UUID{Bytes: id, Valid: true})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}

	return toDomainUser(user), nil
}

func (r *userRepository) UpdateUser(ctx context.Context, u *domain.User) (*domain.User, error) {
	params := UpdateUserParams{
		ID: pgtype.UUID{Bytes: u.ID, Valid: true},
		FullName: pgtype.Text{
			String: u.FullName,
			Valid:  u.FullName != "",
		},
		PhoneNumber: pgtype.Text{
			String: u.PhoneNumber,
			Valid:  u.PhoneNumber != "",
		},
		Role: pgtype.Text{
			String: string(u.Role),
			Valid:  u.Role != "",
		},
	}

	user, err := r.queries.UpdateUser(ctx, params)
	if err != nil {
		return nil, err
	}

	return toDomainUser(user), nil
}

func (r *userRepository) DeleteUser(ctx context.Context, id uuid.UUID) error {
	return r.queries.DeleteUser(ctx, pgtype.UUID{Bytes: id, Valid: true})
}

func (r *userRepository) SetEmailVerified(ctx context.Context, id uuid.UUID, verified bool) (*domain.User, error) {
	user, err := r.queries.SetEmailVerified(ctx, SetEmailVerifiedParams{
		ID:            pgtype.UUID{Bytes: id, Valid: true},
		EmailVerified: verified,
	})
	if err != nil {
		return nil, err
	}
	return toDomainUser(user), nil
}

func (r *userRepository) ListStaff(ctx context.Context, companyID uuid.UUID) ([]*domain.User, error) {
	var rows []User
	var err error
	if companyID == uuid.Nil {
		rows, err = r.queries.ListAllStaff(ctx)
	} else {
		rows, err = r.queries.ListStaffByCompany(ctx, pgtype.UUID{Bytes: companyID, Valid: true})
	}
	if err != nil {
		return nil, err
	}
	out := make([]*domain.User, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainUser(row))
	}
	return out, nil
}

func (r *userRepository) ListOperators(ctx context.Context) ([]*domain.User, error) {
	rows, err := r.queries.ListOperators(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*domain.User, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainUser(row))
	}
	return out, nil
}

type companyRepository struct {
	queries *Queries
}

func NewCompanyRepository(queries *Queries) domain.CompanyRepository {
	return &companyRepository{queries: queries}
}

func (r *companyRepository) CreateCompany(ctx context.Context, name, code string) (*domain.Company, error) {
	row, err := r.queries.CreateCompany(ctx, CreateCompanyParams{
		Name:   name,
		Code:   code,
		Status: "ACTIVE",
	})
	if err != nil {
		return nil, err
	}
	return toDomainCompany(row), nil
}

func (r *companyRepository) GetCompanyByID(ctx context.Context, id uuid.UUID) (*domain.Company, error) {
	row, err := r.queries.GetCompanyByID(ctx, pgtype.UUID{Bytes: id, Valid: true})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCompanyNotFound
		}
		return nil, err
	}
	return toDomainCompany(row), nil
}

func (r *companyRepository) ListCompanies(ctx context.Context) ([]*domain.Company, error) {
	rows, err := r.queries.ListCompanies(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Company, 0, len(rows))
	for _, row := range rows {
		out = append(out, toDomainCompany(row))
	}
	return out, nil
}

func toDomainCompany(c Company) *domain.Company {
	return &domain.Company{
		ID:        uuid.UUID(c.ID.Bytes),
		Name:      c.Name,
		Code:      c.Code,
		Status:    c.Status,
		CreatedAt: c.CreatedAt.Time,
	}
}

type verificationRepository struct {
	queries *Queries
}

func NewVerificationRepository(queries *Queries) domain.VerificationRepository {
	return &verificationRepository{queries: queries}
}

func (r *verificationRepository) CreateVerificationCode(ctx context.Context, userID uuid.UUID, codeHash string, expiresAt time.Time) (*domain.VerificationCode, error) {
	row, err := r.queries.CreateVerificationCode(ctx, CreateVerificationCodeParams{
		UserID:    pgtype.UUID{Bytes: userID, Valid: true},
		CodeHash:  codeHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return nil, err
	}
	return toDomainVerificationCode(row), nil
}

func (r *verificationRepository) GetLatestActiveCode(ctx context.Context, userID uuid.UUID) (*domain.VerificationCode, error) {
	row, err := r.queries.GetLatestActiveVerificationCode(ctx, pgtype.UUID{Bytes: userID, Valid: true})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrInvalidVerificationCode
		}
		return nil, err
	}
	return toDomainVerificationCode(row), nil
}

func (r *verificationRepository) IncrementAttempts(ctx context.Context, id uuid.UUID) (*domain.VerificationCode, error) {
	row, err := r.queries.IncrementVerificationAttempts(ctx, pgtype.UUID{Bytes: id, Valid: true})
	if err != nil {
		return nil, err
	}
	return toDomainVerificationCode(row), nil
}

func (r *verificationRepository) MarkCodeUsed(ctx context.Context, id uuid.UUID) error {
	_, err := r.queries.MarkVerificationCodeUsed(ctx, pgtype.UUID{Bytes: id, Valid: true})
	return err
}

func (r *verificationRepository) InvalidateUserCodes(ctx context.Context, userID uuid.UUID) error {
	return r.queries.InvalidateUserVerificationCodes(ctx, pgtype.UUID{Bytes: userID, Valid: true})
}

func toDomainVerificationCode(v VerificationCode) *domain.VerificationCode {
	var usedAt *time.Time
	if v.UsedAt.Valid {
		t := v.UsedAt.Time
		usedAt = &t
	}
	return &domain.VerificationCode{
		ID:        uuid.UUID(v.ID.Bytes),
		UserID:    uuid.UUID(v.UserID.Bytes),
		CodeHash:  v.CodeHash,
		ExpiresAt: v.ExpiresAt.Time,
		Attempts:  v.Attempts,
		UsedAt:    usedAt,
		CreatedAt: v.CreatedAt.Time,
	}
}

func toDomainUser(u User) *domain.User {
	return &domain.User{
		ID:            uuid.UUID(u.ID.Bytes),
		Email:         u.Email,
		PasswordHash:  u.PasswordHash,
		FullName:      u.FullName,
		PhoneNumber:   u.PhoneNumber,
		Role:          domain.Role(u.Role),
		CompanyID:     uuid.UUID(u.CompanyID.Bytes),
		EmailVerified: u.EmailVerified,
		CreatedAt:     u.CreatedAt.Time,
		UpdatedAt:     u.UpdatedAt.Time,
	}
}
