package config

import (
	"crypto/ed25519"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port                     string
	Env                      string
	DBHost                   string
	DBPort                   string
	DBUser                   string
	DBPassword               string
	DBName                   string
	DatabaseURL              string
	DBSslMode                string
	DBTimeZone               string
	DBAutoMigrate            bool
	DBConnectRetries         int
	DBConnectRetryDelaySec   int
	SupabaseURL              string
	SupabaseServiceRoleKey   string
	SupabaseStorageBucket    string
	SupabaseAssetBucket      string
	SupabaseChatBucket       string
	SupabaseAssetMaxFileSize int64
	SupabaseChatMaxFileSize  int64
	FirebaseDatabaseURL      string
	FirebaseDatabaseSecret   string
	JWTSecret                string
	JWTRefreshSecret         string
	JWTSigningKeyFile        string
	JWTPublicKeyFile         string
	JWTSigningKey            ed25519.PrivateKey
	JWTPublicKey             ed25519.PublicKey
	JWTAccessExpiration      int
	JWTRefreshExpiration     int
	MaxActiveRefreshTokens   int
	CORSAllowedOrigins       string
	FrontendURL              string
	SMTPHost                 string
	SMTPPort                 string
	SMTPUsername             string
	SMTPPassword             string
	SMTPFrom                 string
	BrevoAPIKey              string
}

func LoadConfig() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: No .env file found, reading from system environment variables.")
	}

	databaseURL := getEnv("DATABASE_URL", "")
	// Railway resolves ${{...}} references only in Railway itself.
	if strings.Contains(databaseURL, "${{") {
		databaseURL = ""
	}

	return &Config{
		Port:                     getEnv("PORT", "8080"),
		Env:                      getEnv("ENV", "development"),
		DBHost:                   getEnv("DB_HOST", getEnv("PGHOST", "localhost")),
		DBPort:                   getEnv("DB_PORT", getEnv("PGPORT", "5432")),
		DBUser:                   getEnv("DB_USER", getEnv("PGUSER", "postgres")),
		DBName:                   getEnv("DB_NAME", getEnv("PGDATABASE", "nalakarsa")),
		DatabaseURL:              databaseURL,
		DBSslMode:                getEnv("DB_SSLMODE", "disable"),
		DBTimeZone:               getEnv("DB_TIMEZONE", "Asia/Jakarta"),
		DBAutoMigrate:            getEnvAsBool("DB_AUTO_MIGRATE", true),
		DBConnectRetries:         getEnvAsInt("DB_CONNECT_RETRIES", 10),
		DBConnectRetryDelaySec:   getEnvAsInt("DB_CONNECT_RETRY_DELAY_SECONDS", 2),
		SupabaseURL:              getEnv("SUPABASE_URL", ""),
		SupabaseServiceRoleKey:   getEnv("SUPABASE_SERVICE_ROLE_KEY", ""),
		SupabaseStorageBucket:    getEnv("SUPABASE_STORAGE_BUCKET", ""),
		SupabaseAssetBucket:      getEnv("SUPABASE_ASSET_BUCKET", "assets"),
		SupabaseChatBucket:       getEnv("SUPABASE_CHAT_BUCKET", "Chat-attachments"),
		SupabaseAssetMaxFileSize: int64(getEnvAsInt("SUPABASE_ASSET_MAX_FILE_SIZE", 10485760)),
		SupabaseChatMaxFileSize:  int64(getEnvAsInt("SUPABASE_CHAT_MAX_FILE_SIZE", 10485760)),
		FirebaseDatabaseURL:      getEnv("FIREBASE_DATABASE_URL", ""),
		FirebaseDatabaseSecret:   getEnv("FIREBASE_DATABASE_SECRET", ""),
		JWTAccessExpiration:      getEnvAsInt("JWT_ACCESS_EXPIRATION", 900),
		JWTRefreshExpiration:     getEnvAsInt("JWT_REFRESH_EXPIRATION", 604800),
		MaxActiveRefreshTokens:   getEnvAsInt("MAX_ACTIVE_REFRESH_TOKENS", 5),
		CORSAllowedOrigins:       getEnv("CORS_ALLOWED_ORIGINS", "*"),
		FrontendURL:              getEnv("FRONTEND_URL", "http://localhost:5173"),
		SMTPHost:                 getEnv("SMTP_HOST", ""),
		SMTPPort:                 getEnv("SMTP_PORT", "587"),
		SMTPUsername:             getEnv("SMTP_USERNAME", ""),
		SMTPPassword:             getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:                 getEnv("SMTP_FROM", ""),
		BrevoAPIKey:              getEnv("BREVO_API_KEY", ""),
		// DATABASE_URL is supplied by Railway's Postgres service. DB_PASSWORD is
		// only needed when using the individual DB_* variables locally.
		DBPassword:        getEnv("DB_PASSWORD", getEnv("PGPASSWORD", "")),
		JWTSecret:         getEnv("JWT_SECRET", ""),
		JWTRefreshSecret:  getEnv("JWT_REFRESH_SECRET", ""),
		JWTSigningKeyFile: getEnv("JWT_SIGNING_KEY_FILE", ""),
		JWTPublicKeyFile:  getEnv("JWT_PUBLIC_KEY_FILE", ""),
	}
}
func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}
func getEnvAsInt(key string, defaultValue int) int {
	valueStr := getEnv(key, "")
	if value, err := strconv.Atoi(valueStr); err == nil {
		return value
	}
	return defaultValue
}
func getEnvAsBool(key string, defaultValue bool) bool {
	valueStr := getEnv(key, "")
	if value, err := strconv.ParseBool(valueStr); err == nil {
		return value
	}
	return defaultValue
}
