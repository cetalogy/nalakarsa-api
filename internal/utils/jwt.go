package utils

import (
	"crypto/ed25519"
	"errors"
	"time"

	"nalakarsa/internal/config"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type JWTClaims struct {
	UserID uuid.UUID `json:"user_id"`
	Email  string    `json:"email"`
	Role   string    `json:"role"`
	Type   string    `json:"type,omitempty"`
	jwt.RegisteredClaims
}

const (
	legacyIssuer   = "nalakarsa-backend"
	identityIssuer = "nalakarsa-identity"
	accessAudience = "nalakarsa-api"
	accessType     = "access"
)

type TokenPayload struct {
	Token     string
	ExpiresAt time.Time
}

func GenerateAccessToken(userID uuid.UUID, email, role, secret string, expirationSeconds int) (*TokenPayload, error) {
	now := time.Now()
	expiresAt := now.Add(time.Duration(expirationSeconds) * time.Second)
	claims := &JWTClaims{
		UserID: userID,
		Email:  email,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    legacyIssuer,
		},
	}
	return signToken(jwt.SigningMethodHS256, claims, []byte(secret), expiresAt)
}

// IssueAccessToken can sign service tokens only with Identity's private key.
func IssueAccessToken(userID uuid.UUID, email, role string, cfg *config.Config) (*TokenPayload, error) {
	if !cfg.UsesAsymmetricJWT() {
		return GenerateAccessToken(userID, email, role, cfg.JWTSecret, cfg.JWTAccessExpiration)
	}
	if len(cfg.JWTSigningKey) != ed25519.PrivateKeySize {
		return nil, errors.New("Identity JWT signing key is unavailable")
	}
	now := time.Now()
	expiresAt := now.Add(time.Duration(cfg.JWTAccessExpiration) * time.Second)
	claims := &JWTClaims{
		UserID: userID,
		Email:  email,
		Role:   role,
		Type:   accessType,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    identityIssuer,
			Audience:  jwt.ClaimStrings{accessAudience},
		},
	}
	return signToken(jwt.SigningMethodEdDSA, claims, cfg.JWTSigningKey, expiresAt)
}

func GenerateRefreshToken(userID uuid.UUID, secret string, expirationSeconds int) (*TokenPayload, error) {
	tokenID, err := uuid.NewRandom()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	expiresAt := now.Add(time.Duration(expirationSeconds) * time.Second)
	claims := &jwt.RegisteredClaims{
		Subject:   userID.String(),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
		IssuedAt:  jwt.NewNumericDate(now),
		Issuer:    legacyIssuer,
		ID:        tokenID.String(),
	}
	return signToken(jwt.SigningMethodHS256, claims, []byte(secret), expiresAt)
}

func signToken(method jwt.SigningMethod, claims jwt.Claims, key any, expiresAt time.Time) (*TokenPayload, error) {
	token := jwt.NewWithClaims(method, claims)
	tokenString, err := token.SignedString(key)
	if err != nil {
		return nil, err
	}

	return &TokenPayload{
		Token:     tokenString,
		ExpiresAt: expiresAt,
	}, nil
}

func ValidateAccessToken(tokenString string, cfg *config.Config) (*JWTClaims, error) {
	if !cfg.UsesAsymmetricJWT() {
		return ValidateToken(tokenString, cfg.JWTSecret)
	}
	if len(cfg.JWTPublicKey) != ed25519.PublicKeySize {
		return nil, errors.New("Identity JWT public key is unavailable")
	}
	claims := &JWTClaims{}
	_, err := jwt.ParseWithClaims(tokenString, claims, func(*jwt.Token) (any, error) {
		return cfg.JWTPublicKey, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}), jwt.WithExpirationRequired(),
		jwt.WithIssuer(identityIssuer), jwt.WithAudience(accessAudience))
	if err != nil {
		return nil, err
	}
	userID, err := uuid.Parse(claims.Subject)
	if err != nil || userID == uuid.Nil || claims.Type != accessType || (claims.UserID != uuid.Nil && claims.UserID != userID) {
		return nil, errors.New("invalid access token claims")
	}
	claims.UserID = userID
	return claims, nil
}

func ValidateToken(tokenString, secret string) (*JWTClaims, error) {
	if secret == "" {
		return nil, errors.New("legacy JWT secret is unavailable")
	}
	claims := &JWTClaims{}
	_, err := jwt.ParseWithClaims(tokenString, claims, func(*jwt.Token) (any, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired(), jwt.WithIssuer(legacyIssuer))

	if err != nil {
		return nil, err
	}

	if claims.UserID == uuid.Nil {
		return nil, errors.New("invalid token claims")
	}

	return claims, nil
}
