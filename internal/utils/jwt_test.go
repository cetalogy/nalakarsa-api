package utils

import (
	"crypto/ed25519"
	"testing"
	"time"

	"nalakarsa/internal/config"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestServiceAccessTokenRequiresIdentityProfile(t *testing.T) {
	publicKey, signingKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	_, unrelatedKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWTPublicKey: publicKey, JWTSecret: "legacy-key"}
	userID := uuid.New()
	for _, test := range []struct {
		name string
		key  any
		alg  jwt.SigningMethod
		edit func(jwt.MapClaims)
	}{
		{name: "valid", key: signingKey, alg: jwt.SigningMethodEdDSA},
		{name: "legacy HMAC", key: []byte(cfg.JWTSecret), alg: jwt.SigningMethodHS256},
		{name: "public key used as HMAC", key: []byte(publicKey), alg: jwt.SigningMethodHS256},
		{name: "untrusted key", key: unrelatedKey, alg: jwt.SigningMethodEdDSA},
		{name: "wrong issuer", key: signingKey, alg: jwt.SigningMethodEdDSA, edit: func(claims jwt.MapClaims) { claims["iss"] = "other" }},
		{name: "wrong audience", key: signingKey, alg: jwt.SigningMethodEdDSA, edit: func(claims jwt.MapClaims) { claims["aud"] = "other" }},
		{name: "wrong type", key: signingKey, alg: jwt.SigningMethodEdDSA, edit: func(claims jwt.MapClaims) { claims["type"] = "refresh" }},
		{name: "missing expiration", key: signingKey, alg: jwt.SigningMethodEdDSA, edit: func(claims jwt.MapClaims) { delete(claims, "exp") }},
		{name: "expired", key: signingKey, alg: jwt.SigningMethodEdDSA, edit: func(claims jwt.MapClaims) { claims["exp"] = time.Now().Add(-time.Minute).Unix() }},
		{name: "invalid subject", key: signingKey, alg: jwt.SigningMethodEdDSA, edit: func(claims jwt.MapClaims) { claims["sub"] = "invalid" }},
		{name: "conflicting user ID", key: signingKey, alg: jwt.SigningMethodEdDSA, edit: func(claims jwt.MapClaims) { claims["user_id"] = uuid.New().String() }},
	} {
		t.Run(test.name, func(t *testing.T) {
			claims := jwt.MapClaims{"sub": userID.String(), "iss": "nalakarsa-identity", "aud": "nalakarsa-api", "type": "access", "exp": time.Now().Add(time.Minute).Unix()}
			if test.edit != nil {
				test.edit(claims)
			}
			value, err := jwt.NewWithClaims(test.alg, claims).SignedString(test.key)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := ValidateAccessToken(value, cfg)
			if test.name == "valid" {
				if err != nil || parsed.UserID != userID {
					t.Fatalf("valid Identity token was rejected or mapped to the wrong user: %+v, %v", parsed, err)
				}
			} else if err == nil {
				t.Fatal("invalid service token was accepted")
			}
		})
	}
	if _, err := IssueAccessToken(userID, "", "", cfg); err == nil {
		t.Fatal("verification-only configuration issued an access token")
	}

	signed, err := IssueAccessToken(userID, "user@example.test", "praktisi", &config.Config{
		JWTPublicKey: publicKey, JWTSigningKey: signingKey, JWTAccessExpiration: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ValidateAccessToken(signed.Token, cfg)
	if err != nil || claims.UserID != userID || claims.Role != "praktisi" {
		t.Fatalf("Identity's access token did not validate: %+v, %v", claims, err)
	}
}

func TestRefreshTokenIsUniqueAcrossIssuances(t *testing.T) {
	userID := uuid.New()
	first, err := GenerateRefreshToken(userID, "refresh-key", 60)
	if err != nil {
		t.Fatal(err)
	}
	second, err := GenerateRefreshToken(userID, "refresh-key", 60)
	if err != nil {
		t.Fatal(err)
	}
	if first.Token == second.Token {
		t.Fatal("consecutive refresh token issuances returned identical tokens")
	}
}
