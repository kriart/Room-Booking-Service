package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/http/dto"
	"room-booking-service/internal/service"
)

const (
	adminUserID = "11111111-1111-1111-1111-111111111111"
	plainUserID = "22222222-2222-2222-2222-222222222222"
)

type AuthHandler struct {
	jwt     auth.JWTManager
	service service.AuthService
}

func NewAuthHandler(jwt auth.JWTManager, service service.AuthService) AuthHandler {
	return AuthHandler{jwt: jwt, service: service}
}

// DummyLogin godoc
// @Summary Get test JWT by role
// @Produce json
// @Accept json
// @Param request body dto.DummyLoginRequest true "Role payload"
// @Success 200 {object} dto.TokenResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /dummyLogin [post]
func (h AuthHandler) DummyLogin(w http.ResponseWriter, r *http.Request) {
	var request dto.DummyLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}

	var claims auth.Claims
	switch request.Role {
	case "admin":
		claims = auth.Claims{UserID: adminUserID, Role: "admin"}
	case "user":
		claims = auth.Claims{UserID: plainUserID, Role: "user"}
	default:
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "role must be admin or user")
		return
	}

	token, err := h.jwt.Issue(claims, time.Now().UTC(), 24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to issue token")
		return
	}

	writeJSON(w, http.StatusOK, dto.TokenResponse{Token: token})
}

// Register godoc
// @Summary Register user
// @Produce json
// @Accept json
// @Param request body dto.RegisterRequest true "Register payload"
// @Success 201 {object} dto.UserResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /register [post]
func (h AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var request dto.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}

	user, err := h.service.Register(r.Context(), service.RegisterInput{
		Email:    request.Email,
		Password: request.Password,
		Role:     request.Role,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, dto.UserResponse{User: user})
}

// Login godoc
// @Summary Login by email and password
// @Produce json
// @Accept json
// @Param request body dto.LoginRequest true "Login payload"
// @Success 200 {object} dto.TokenResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /login [post]
func (h AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var request dto.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid credentials")
		return
	}

	token, err := h.service.Login(r.Context(), service.LoginInput{
		Email:    request.Email,
		Password: request.Password,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, dto.TokenResponse{Token: token})
}
