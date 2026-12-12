package config

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigureJWTUsesOnlyTheRoleKeys(t *testing.T) {
	publicKey, signingKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	publicDER, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(signingKey)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeKey := func(name, pemType string, data []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: pemType, Bytes: data}), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	publicPath := writeKey("public.pem", "PUBLIC KEY", publicDER)
	signingPath := writeKey("private.pem", "PRIVATE KEY", privateDER)
	otherKey, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	otherDER, err := x509.MarshalPKIXPublicKey(otherKey)
	if err != nil {
		t.Fatal(err)
	}
	otherPath := writeKey("other.pem", "PUBLIC KEY", otherDER)

	for _, test := range []struct {
		name  string
		role  string
		cfg   Config
		valid bool
	}{
		{"Identity", "identity", Config{JWTPublicKeyFile: publicPath, JWTSigningKeyFile: signingPath, JWTRefreshSecret: "refresh-key"}, true},
		{"Identity missing refresh secret", "identity", Config{JWTPublicKeyFile: publicPath, JWTSigningKeyFile: signingPath}, false},
		{"Identity mismatched keys", "identity", Config{JWTPublicKeyFile: otherPath, JWTSigningKeyFile: signingPath, JWTRefreshSecret: "refresh-key"}, false},
		{"Community", "community", Config{JWTPublicKeyFile: publicPath}, true},
		{"Timeline", "timeline", Config{JWTPublicKeyFile: publicPath}, true},
		{"Community cannot receive signing key", "community", Config{JWTPublicKeyFile: publicPath, JWTSigningKeyFile: signingPath}, false},
		{"Timeline cannot receive refresh secret", "timeline", Config{JWTPublicKeyFile: publicPath, JWTRefreshSecret: "refresh-key"}, false},
		{"Timeline cannot fall back to HMAC", "timeline", Config{JWTSecret: "legacy-key"}, false},
		{"Legacy", "", Config{JWTSecret: "legacy-key", JWTRefreshSecret: "refresh-key"}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := ConfigureJWT(&test.cfg, test.role); (err == nil) != test.valid {
				t.Fatalf("ConfigureJWT() returned %v, want valid: %v", err, test.valid)
			}
		})
	}
}
