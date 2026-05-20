package service

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/repository/postgres"
)

type authStoreStub struct {
	createUserFn     func(ctx context.Context, params postgres.CreateUserParams) (domain.User, error)
	getUserByEmailFn func(ctx context.Context, email string) (*domain.User, string, error)
}

func (s authStoreStub) CreateUser(ctx context.Context, params postgres.CreateUserParams) (domain.User, error) {
	return s.createUserFn(ctx, params)
}

func (s authStoreStub) GetUserByEmail(ctx context.Context, email string) (*domain.User, string, error) {
	return s.getUserByEmailFn(ctx, email)
}

func TestAuthServiceRegisterInvalidRole(t *testing.T) {
	t.Parallel()

	service := NewAuthService(authStoreStub{}, auth.NewJWTManager("secret"))
	_, err := service.Register(context.Background(), RegisterInput{
		Email:    "user@example.com",
		Password: "password",
		Role:     "manager",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestAuthServiceLoginInvalidCredentials(t *testing.T) {
	t.Parallel()

	service := NewAuthService(authStoreStub{
		getUserByEmailFn: func(ctx context.Context, email string) (*domain.User, string, error) {
			return nil, "", nil
		},
	}, auth.NewJWTManager("secret"))

	_, err := service.Login(context.Background(), LoginInput{
		Email:    "user@example.com",
		Password: "password",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestAuthServiceRegisterSuccess(t *testing.T) {
	t.Parallel()

	service := NewAuthService(authStoreStub{
		createUserFn: func(ctx context.Context, params postgres.CreateUserParams) (domain.User, error) {
			return domain.User{ID: "user-1", Email: params.Email, Role: params.Role}, nil
		},
		getUserByEmailFn: func(ctx context.Context, email string) (*domain.User, string, error) { return nil, "", nil },
	}, auth.NewJWTManager("secret"))

	user, err := service.Register(context.Background(), RegisterInput{Email: "user@example.com", Password: "password", Role: "user"})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if user.Email != "user@example.com" {
		t.Fatalf("unexpected email: %s", user.Email)
	}
}

func TestAuthServiceLoginSuccess(t *testing.T) {
	t.Parallel()

	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("GenerateFromPassword() error = %v", err)
	}
	service := NewAuthService(authStoreStub{
		createUserFn: func(ctx context.Context, params postgres.CreateUserParams) (domain.User, error) {
			return domain.User{}, nil
		},
		getUserByEmailFn: func(ctx context.Context, email string) (*domain.User, string, error) {
			return &domain.User{ID: "user-1", Role: "user"}, string(hash), nil
		},
	}, auth.NewJWTManager("secret"))

	token, err := service.Login(context.Background(), LoginInput{Email: "user@example.com", Password: "password"})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if token == "" {
		t.Fatal("expected token")
	}
}
