package config

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"
)

func (cfg *Config) UsesAsymmetricJWT() bool {
	return cfg.JWTPublicKeyFile != "" || cfg.JWTSigningKeyFile != "" || len(cfg.JWTPublicKey) > 0 || len(cfg.JWTSigningKey) > 0
}

// ConfigureJWT loads the role's configured keys before serving requests. The
// empty service name identifies the all-in-one server.
func ConfigureJWT(cfg *Config, service string) error {
	if service == "" && !cfg.UsesAsymmetricJWT() {
		if strings.TrimSpace(cfg.JWTSecret) == "" || strings.TrimSpace(cfg.JWTRefreshSecret) == "" {
			return errors.New("JWT_SECRET and JWT_REFRESH_SECRET are required in legacy mode")
		}
		return nil
	}

	var signingKey ed25519.PrivateKey
	switch service {
	case "", "identity":
		if strings.TrimSpace(cfg.JWTRefreshSecret) == "" {
			return errors.New("JWT_REFRESH_SECRET is required for Identity")
		}
		privateDER, err := jwtKeyDER(cfg.JWTSigningKeyFile, "JWT_SIGNING_KEY_FILE", "PRIVATE KEY")
		if err != nil {
			return err
		}
		parsed, err := x509.ParsePKCS8PrivateKey(privateDER)
		var ok bool
		signingKey, ok = parsed.(ed25519.PrivateKey)
		if err != nil || !ok {
			return errors.New("JWT_SIGNING_KEY_FILE must contain an Ed25519 PKCS#8 private key")
		}
	case "community", "timeline":
		if cfg.JWTSigningKeyFile != "" || len(cfg.JWTSigningKey) != 0 || cfg.JWTRefreshSecret != "" {
			return errors.New("JWT_SIGNING_KEY_FILE and JWT_REFRESH_SECRET are reserved for Identity")
		}
	default:
		return fmt.Errorf("unknown service %q", service)
	}
	publicDER, err := jwtKeyDER(cfg.JWTPublicKeyFile, "JWT_PUBLIC_KEY_FILE", "PUBLIC KEY")
	if err != nil {
		return err
	}
	parsed, err := x509.ParsePKIXPublicKey(publicDER)
	publicKey, ok := parsed.(ed25519.PublicKey)
	if err != nil || !ok {
		return errors.New("JWT_PUBLIC_KEY_FILE must contain an Ed25519 PKIX public key")
	}
	if len(signingKey) != 0 && !publicKey.Equal(signingKey.Public()) {
		return errors.New("JWT_PUBLIC_KEY_FILE does not match JWT_SIGNING_KEY_FILE")
	}
	cfg.JWTPublicKey = publicKey
	cfg.JWTSigningKey = signingKey
	return nil
}

func jwtKeyDER(path, envName, pemType string) ([]byte, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("%s is required", envName)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", envName, err)
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != pemType || len(bytes.TrimSpace(rest)) != 0 {
		return nil, fmt.Errorf("%s must contain a PEM %s", envName, pemType)
	}
	return block.Bytes, nil
}
