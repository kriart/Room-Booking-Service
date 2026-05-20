package service

import (
	"context"
	"net/mail"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/repository/postgres"
)

type authStore interface {
	CreateUser(ctx context.Context, params postgres.CreateUserParams) (domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (*domain.User, string, error)
}

type AuthService struct {
	store authStore
	jwt   auth.JWTManager
}

type RegisterInput struct {
	Email    string
	Password string
	Role     string
}

type LoginInput struct {
	Email    string
	Password string
}

func NewAuthService(store authStore, jwt auth.JWTManager) AuthService {
	return AuthService{store: store, jwt: jwt}
}

func (s AuthService) Register(ctx context.Context, input RegisterInput) (domain.User, error) {
	email := strings.TrimSpace(strings.ToLower(input.Email))
	if _, err := mail.ParseAddress(email); err != nil {
		return domain.User{}, domain.NewAPIError(400, "INVALID_REQUEST", "invalid email")
	}
	if input.Password == "" {
		return domain.User{}, domain.NewAPIError(400, "INVALID_REQUEST", "password is required")
	}
	if !isKnownRole(input.Role) {
		return domain.User{}, domain.NewAPIError(400, "INVALID_REQUEST", "role must be admin or user")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, domain.NewAPIError(500, "INTERNAL_ERROR", "failed to hash password")
	}

	return s.store.CreateUser(ctx, postgres.CreateUserParams{
		Email:        email,
		PasswordHash: string(hash),
		Role:         input.Role,
	})
}

func (s AuthService) Login(ctx context.Context, input LoginInput) (string, error) {
	email := strings.TrimSpace(strings.ToLower(input.Email))
	if _, err := mail.ParseAddress(email); err != nil {
		return "", domain.NewAPIError(401, "UNAUTHORIZED", "invalid credentials")
	}

	user, passwordHash, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		return "", err
	}
	if user == nil || passwordHash == "" {
		return "", domain.NewAPIError(401, "UNAUTHORIZED", "invalid credentials")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(input.Password)); err != nil {
		return "", domain.NewAPIError(401, "UNAUTHORIZED", "invalid credentials")
	}

	return s.jwt.Issue(auth.Claims{UserID: user.ID, Role: user.Role}, time.Now().UTC(), 24*time.Hour)
}
