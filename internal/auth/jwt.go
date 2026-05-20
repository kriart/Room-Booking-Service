package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type tokenHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type tokenPayload struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
	Issued int64  `json:"iat"`
	Expiry int64  `json:"exp"`
}

type JWTManager struct {
	secret []byte
}

func NewJWTManager(secret string) JWTManager {
	return JWTManager{secret: []byte(secret)}
}

func (m JWTManager) Issue(claims Claims, now time.Time, ttl time.Duration) (string, error) {
	headerPart, err := encodeSegment(tokenHeader{
		Alg: "HS256",
		Typ: "JWT",
	})
	if err != nil {
		return "", fmt.Errorf("encode header: %w", err)
	}

	payloadPart, err := encodeSegment(tokenPayload{
		UserID: claims.UserID,
		Role:   claims.Role,
		Issued: now.Unix(),
		Expiry: now.Add(ttl).Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("encode payload: %w", err)
	}

	unsigned := headerPart + "." + payloadPart
	signature := signHS256(unsigned, m.secret)

	return unsigned + "." + signature, nil
}

func (m JWTManager) Parse(token string, now time.Time) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, fmt.Errorf("invalid token format")
	}

	unsigned := parts[0] + "." + parts[1]
	expectedSignature := signHS256(unsigned, m.secret)
	if !hmac.Equal([]byte(parts[2]), []byte(expectedSignature)) {
		return Claims{}, fmt.Errorf("invalid token signature")
	}

	var payload tokenPayload
	if err := decodeSegment(parts[1], &payload); err != nil {
		return Claims{}, fmt.Errorf("decode payload: %w", err)
	}

	if payload.UserID == "" || payload.Role == "" {
		return Claims{}, fmt.Errorf("invalid token claims")
	}
	if now.Unix() > payload.Expiry {
		return Claims{}, fmt.Errorf("token expired")
	}

	return Claims{
		UserID: payload.UserID,
		Role:   payload.Role,
	}, nil
}

func encodeSegment(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeSegment(value string, out any) error {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(decoded, out)
}

func signHS256(unsigned string, secret []byte) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(unsigned))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
