package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"nalakarsa/identity/database"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync/atomic"
	"testing"

	communitymodel "nalakarsa/community/model"
	identitymodel "nalakarsa/identity/model"
	"nalakarsa/internal/config"
	"nalakarsa/internal/utils"
	timelinemodel "nalakarsa/timeline/model"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestIdentityProfileAndFollowContracts(t *testing.T) {
	dsn := os.Getenv("IDENTITY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("IDENTITY_TEST_DATABASE_URL is required for PostgreSQL integration")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		IgnoreRelationshipsWhenMigrating:         true,
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx := db.Begin()
	defer tx.Rollback()
	schema := "identity_test_" + uuid.New().String()[:8]
	for _, stmt := range []string{
		`CREATE EXTENSION IF NOT EXISTS "uuid-ossp"`,
		`CREATE SCHEMA ` + schema,
		`SET LOCAL search_path TO ` + schema + `, public`,
		`CREATE TABLE service_outbox (id bigint GENERATED ALWAYS AS IDENTITY, destination text, kind text, aggregate_key text, payload jsonb)`,
	} {
		if err := tx.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := database.Migrate(tx); err != nil {
		t.Fatal(err)
	}
	for _, model := range []any{&communitymodel.Project{}, &communitymodel.Connection{}, &communitymodel.Discussion{}, &timelinemodel.Publication{}, &communitymodel.Notification{}} {
		if tx.Migrator().HasTable(model) {
			t.Fatalf("migration created table outside Identity ownership: %T", model)
		}
	}

	ada := identitymodel.User{
		ID: uuid.New(), Email: "ada@example.test", PasswordHash: "password-hash",
		FirstName: "Ada", LastName: "Lovelace", FullName: "Ada Lovelace", Role: "akademisi",
		Expertise: "Mathematics", AvatarURL: "https://cdn.example/ada.png",
		SecurityAnswerHash: "security-hash", EmailVerificationCodeHash: "verification-hash",
	}
	alan := identitymodel.User{ID: uuid.New(), Email: "alan@example.test", PasswordHash: "password-hash", FullName: "Alan Turing", Role: "akademisi"}
	if err := tx.Create(&[]identitymodel.User{ada, alan}).Error; err != nil {
		t.Fatal(err)
	}

	var statsUnavailable atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/internal/v1/user-stats/"+ada.ID.String() ||
			r.Header.Get("Authorization") != "Bearer identity-test-token" {
			t.Errorf("unexpected Community request %s %s", r.Method, r.URL.Path)
		}
		if statsUnavailable.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"project_count":5,"discussion_count":7,"connection_count":13}`))
	}))
	defer upstream.Close()
	t.Setenv("COMMUNITY_BASE_URL", upstream.URL)
	t.Setenv("IDENTITY_TO_COMMUNITY_TOKEN", "identity-test-token")
	t.Setenv("COMMUNITY_TO_IDENTITY_TOKEN", "community-test-token")
	t.Setenv("TIMELINE_TO_COMMUNITY_TOKEN", "timeline-test-token")
	gin.SetMode(gin.TestMode)
	router := gin.New()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWTPublicKey: publicKey, JWTSigningKey: privateKey, JWTAccessExpiration: 300}
	if err := Configure(cfg, tx, router); err != nil {
		t.Fatal(err)
	}
	request := func(method, path, token string, wantStatus int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != wantStatus {
			t.Fatalf("%s %s: got %d, want %d (%s)", method, path, w.Code, wantStatus, w.Body)
		}
		return w.Body.Bytes()
	}
	privatePath := "/internal/v1/profiles/" + ada.ID.String()
	request(http.MethodGet, privatePath, "", http.StatusUnauthorized)
	request(http.MethodGet, privatePath, "invalid-token", http.StatusUnauthorized)
	request(http.MethodGet, privatePath, "identity-test-token", http.StatusUnauthorized)
	request(http.MethodGet, privatePath, "timeline-test-token", http.StatusUnauthorized)
	request(http.MethodGet, "/internal/v1/profiles/invalid", "community-test-token", http.StatusBadRequest)
	request(http.MethodGet, "/internal/v1/profiles/"+uuid.NewString(), "community-test-token", http.StatusNotFound)
	profile := request(http.MethodGet, privatePath, "community-test-token", http.StatusOK)
	var fields map[string]any
	if err := json.Unmarshal(profile, &fields); err != nil {
		t.Fatal(err)
	}
	wantFields := map[string]any{
		"id": ada.ID.String(), "full_name": "Ada Lovelace", "first_name": "Ada", "last_name": "Lovelace",
		"prefix_title": "", "suffix_title": "", "role": "akademisi", "affiliation": "", "location": "",
		"avatar_url": "https://cdn.example/ada.png", "expertise": "Mathematics", "deleted": false,
	}
	if !reflect.DeepEqual(fields, wantFields) {
		t.Fatalf("unexpected public projection: %s", profile)
	}
	var outbox []struct {
		Destination string
		Payload     []byte
	}
	load := func(key, kind string) {
		t.Helper()
		outbox = nil
		if err := tx.Table("service_outbox").Where("aggregate_key = ? AND kind = ?", key, kind).Order("id").Find(&outbox).Error; err != nil {
			t.Fatal(err)
		}
	}
	load(ada.ID.String(), "profile.changed.v1")
	if len(outbox) != 2 || outbox[0].Destination != "community" || outbox[1].Destination != "timeline" ||
		!bytes.Equal(outbox[0].Payload, profile) || !bytes.Equal(outbox[1].Payload, profile) {
		t.Fatalf("unexpected profile events: %+v", outbox)
	}
	if err := tx.Model(&ada).Updates(map[string]any{"password_hash": "new-password-hash", "email_verification_code_hash": "new-verification-hash"}).Error; err != nil {
		t.Fatal(err)
	}
	publicPath := "/api/v1/users/" + ada.ID.String()
	stats := request(http.MethodGet, publicPath+"/stats", "", http.StatusOK)
	for _, expected := range []string{`"connection_count":13`, `"project_count":5`, `"discussion_count":7`, `"discussions_count":7`} {
		if !bytes.Contains(stats, []byte(expected)) {
			t.Fatalf("stats missing %s: %s", expected, stats)
		}
	}
	publicProfile := request(http.MethodGet, publicPath, "", http.StatusOK)
	if !bytes.Contains(publicProfile, []byte(`"stats":{"connection_count":13,"project_count":5,"discussion_count":7,"view_count":1}`)) {
		t.Fatalf("public profile missing stats: %s", publicProfile)
	}
	statsUnavailable.Store(true)
	publicProfile = request(http.MethodGet, publicPath, "", http.StatusOK)
	if !bytes.Contains(publicProfile, []byte(`"stats":{"connection_count":0,"project_count":0,"discussion_count":0,"view_count":2}`)) {
		t.Fatalf("unexpected stats during Community outage: %s", publicProfile)
	}
	load(ada.ID.String(), "profile.changed.v1")
	if len(outbox) != 2 {
		t.Fatalf("password/verification/view changes emitted public profile events: %d", len(outbox))
	}
	if err := tx.Model(&ada).Update("affiliation", "Analytical Engine Institute").Error; err != nil {
		t.Fatal(err)
	}
	updated := request(http.MethodGet, privatePath, "community-test-token", http.StatusOK)
	load(ada.ID.String(), "profile.changed.v1")
	if len(outbox) != 4 || !bytes.Contains(updated, []byte("Analytical Engine Institute")) ||
		!bytes.Equal(outbox[2].Payload, updated) || !bytes.Equal(outbox[3].Payload, updated) {
		t.Fatalf("mutable public fields did not reach peers: %+v", outbox)
	}
	access, err := utils.IssueAccessToken(alan.ID, alan.Email, alan.Role, cfg)
	if err != nil {
		t.Fatal(err)
	}
	followPath := publicPath + "/follow"
	request(http.MethodPost, followPath, "", http.StatusUnauthorized)
	request(http.MethodPost, followPath, access.Token, http.StatusOK)
	request(http.MethodPost, followPath, access.Token, http.StatusOK)
	request(http.MethodDelete, followPath, access.Token, http.StatusOK)
	request(http.MethodDelete, followPath, access.Token, http.StatusOK)
	load(alan.ID.String()+":"+ada.ID.String(), "follow.changed.v1")
	if len(outbox) != 4 || outbox[0].Destination != "community" || outbox[1].Destination != "timeline" ||
		!bytes.Contains(outbox[0].Payload, []byte(`"following": true`)) ||
		!bytes.Contains(outbox[2].Payload, []byte(`"following": false`)) {
		t.Fatalf("unexpected follow events: %+v", outbox)
	}
	if err := tx.Delete(&ada).Error; err != nil {
		t.Fatal(err)
	}
	tombstone := request(http.MethodGet, privatePath, "community-test-token", http.StatusOK)
	if !bytes.Contains(tombstone, []byte(`"deleted": true`)) || bytes.Contains(tombstone, []byte("Ada Lovelace")) {
		t.Fatalf("unexpected profile tombstone: %s", tombstone)
	}
	load(ada.ID.String(), "profile.changed.v1")
	if len(outbox) != 6 || !bytes.Equal(outbox[4].Payload, tombstone) || !bytes.Equal(outbox[5].Payload, tombstone) {
		t.Fatalf("missing matching tombstones: %+v", outbox)
	}
}
