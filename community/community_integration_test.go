package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"nalakarsa/community/model"
	"nalakarsa/internal/config"
	"nalakarsa/internal/servicebus"
	"nalakarsa/internal/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Run against a disposable PostgreSQL database after running the Community binary with -migrate.
func TestCommunityPrivateContentAndApproval(t *testing.T) {
	dsn := os.Getenv("COMMUNITY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("COMMUNITY_TEST_DATABASE_URL is unset")
	}
	db, err := gorm.Open(postgres.Open(dsn))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("IDENTITY_TO_COMMUNITY_TOKEN", "integration-identity")
	t.Setenv("TIMELINE_TO_COMMUNITY_TOKEN", "integration-timeline")
	t.Setenv("IDENTITY_BASE_URL", "")
	rollback := errors.New("roll back test transaction")
	err = db.Transaction(func(tx *gorm.DB) error {
		router := gin.New()
		cfg := &config.Config{JWTSecret: "integration-web-client"}
		if err := Configure(cfg, tx, router); err != nil {
			t.Fatal(err)
		}
		request := func(method, path, token, body string, status int) []byte {
			t.Helper()
			req := httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			if token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			if res.Code != status {
				t.Fatalf("%s %s = %d, want %d. %s", method, path, res.Code, status, res.Body.String())
			}
			return res.Body.Bytes()
		}
		newActor := func(name string, eventID int64) (uuid.UUID, string) {
			t.Helper()
			id := uuid.New()
			payload, _ := json.Marshal(model.ProfileProjection{ID: id, FullName: name})
			event, _ := json.Marshal(servicebus.Event{ID: eventID, Kind: "profile.changed.v1", AggregateKey: id.String(), Payload: payload})
			request("POST", "/internal/v1/events", "integration-identity", string(event), 204)
			token, err := utils.GenerateAccessToken(id, name+"@example.test", "akademisi", cfg.JWTSecret, 120)
			if err != nil {
				t.Fatal(err)
			}
			return id, token.Token
		}
		dataID := func(body []byte) uuid.UUID {
			t.Helper()
			var response struct {
				Data struct {
					ID uuid.UUID `json:"id"`
				} `json:"data"`
			}
			if err := json.Unmarshal(body, &response); err != nil || response.Data.ID == uuid.Nil {
				t.Fatalf("missing response ID: %s", body)
			}
			return response.Data.ID
		}

		owner, ownerToken := newActor("Owner", 9001)
		applicant, applicantToken := newActor("Applicant", 9002)
		discussion := dataID(request("POST", "/api/v1/discussions", ownerToken, `{"title":"A topic","description":"First draft","category":"Testing"}`, 201))
		topicPath := "/api/v1/discussions/" + discussion.String()
		requestBody := `{"items":[{"kind":"discussion","id":"` + discussion.String() + `"}]}`
		request("POST", "/internal/v1/feed/visible", "integration-identity", requestBody, 401)
		if visible := request("POST", "/internal/v1/feed/visible", "integration-timeline", requestBody, 200); !bytes.Contains(visible, []byte(discussion.String())) {
			t.Fatalf("public topic missing from live check: %s", visible)
		}
		request("PATCH", topicPath, ownerToken, `{"visibility":"private","description":"This must stay private"}`, 200)
		request("GET", topicPath, "", "", 404)
		request("GET", topicPath+"/replies", applicantToken, "", 404)
		request("POST", topicPath+"/replies", applicantToken, `{"content":"Denied"}`, 404)
		request("POST", topicPath+"/upvote", applicantToken, "", 404)
		request("GET", topicPath, ownerToken, "", 200)
		request("POST", topicPath+"/collaboration", applicantToken, "", 403)
		request("POST", topicPath+"/collaboration", ownerToken, "", 200)
		if visible := request("POST", "/internal/v1/feed/visible", "integration-timeline", requestBody, 200); bytes.Contains(visible, []byte(discussion.String())) {
			t.Fatalf("private topic in live check: %s", visible)
		}
		var payload string
		err := tx.Raw("SELECT payload::text FROM service_outbox WHERE aggregate_key = ? ORDER BY id DESC LIMIT 1", discussion.String()).Scan(&payload).Error
		if err != nil || strings.Contains(payload, "This must stay private") || !strings.Contains(payload, `"deleted": true`) {
			t.Fatalf("expected redacted tombstone, got %s (%v)", payload, err)
		}

		request("PATCH", topicPath, ownerToken, `{"visibility":"open","description":"Public again"}`, 200)
		applicationID := dataID(request("POST", topicPath+"/collaboration-requests", applicantToken, `{"proposed_contribution":"Share results"}`, 201))
		approve := "/api/v1/collaborations/requests/" + applicationID.String() + "/approve"
		request("PATCH", approve, ownerToken, `{"visibility":"unknown"}`, 400)
		request("PATCH", approve, ownerToken, `{"visibility":"private","title":"Private collaboration"}`, 200)
		request("PATCH", approve, ownerToken, "", 409)

		var collab model.CollaborationRequest
		if err := tx.First(&collab, "id = ?", applicationID).Error; err != nil || collab.ProjectID == nil {
			t.Fatalf("approval did not persist project linkage: %v", err)
		}
		var chat model.GroupChat
		if err := tx.Preload("Topic").First(&chat, "project_id = ?", *collab.ProjectID).Error; err != nil || chat.Topic == nil || chat.Topic.ID != discussion {
			t.Fatalf("fresh group chat FK/preload invalid: %#v (%v)", chat, err)
		}
		projectPath := "/api/v1/projects/" + collab.ProjectID.String()
		request("GET", projectPath, "", "", 404)
		request("GET", projectPath+"/members", applicantToken, "", 200)
		request("GET", "/api/v1/users/me/projects", applicantToken, "", 200)
		request("POST", "/api/v1/chats/groups/"+chat.ID.String()+"/messages", applicantToken, `{"content":"Hello"}`, 201)
		request("PATCH", "/api/v1/chats/groups/"+chat.ID.String(), ownerToken, `{"description":"A group description"}`, 200)
		request("GET", "/internal/v1/user-stats/"+owner.String(), "integration-identity", "", 200)

		connection := dataID(request("POST", "/api/v1/connections/requests", applicantToken, `{"target_user_id":"`+owner.String()+`"}`, 201))
		request("PATCH", "/api/v1/connections/requests/"+connection.String()+"/accept", ownerToken, "", 200)
		request("GET", "/api/v1/users/me/partners", applicantToken, "", 200)

		direct := dataID(request("POST", "/api/v1/conversations/direct", ownerToken, `{"recipient_id":"`+applicant.String()+`"}`, 200))
		reversed := dataID(request("POST", "/api/v1/conversations/direct", applicantToken, `{"recipient_id":"`+owner.String()+`"}`, 200))
		if direct != reversed {
			t.Fatalf("direct conversation was duplicated: %s and %s", direct, reversed)
		}
		request("POST", "/api/v1/conversations/"+direct.String()+"/messages", applicantToken, `{"body":"Hi"}`, 201)

		openProject := dataID(request("POST", "/api/v1/projects", ownerToken, `{"title":"Project for applications","description":"Open roles","category":"Testing"}`, 201))
		openPath := "/api/v1/projects/" + openProject.String()
		request("PATCH", openPath, ownerToken, `{"status":"open"}`, 200)
		entry := dataID(request("POST", openPath+"/applications", applicantToken, `{"message":"Can help"}`, 201))
		entryPath := openPath + "/applications/" + entry.String()
		request("PATCH", entryPath, ownerToken, `{"status":"accepted"}`, 200)
		request("PATCH", entryPath, ownerToken, `{"status":"accepted"}`, 200)
		request("PATCH", entryPath, ownerToken, `{"status":"rejected"}`, 400)
		var activeMembers int64
		if err := tx.Model(&model.ProjectMember{}).Where("project_id = ? AND user_id = ? AND status = 'active'", openProject, applicant).Count(&activeMembers).Error; err != nil || activeMembers != 1 {
			t.Fatalf("application acceptance should create one active member, got %d (%v)", activeMembers, err)
		}

		followPayload, _ := json.Marshal(map[string]any{"follower_id": applicant, "following_id": owner, "following": true})
		follow, _ := json.Marshal(servicebus.Event{ID: 9003, Kind: "follow.changed.v1", AggregateKey: applicant.String() + ":" + owner.String(), Payload: followPayload})
		request("POST", "/internal/v1/events", "integration-identity", string(follow), 204)
		request("POST", "/internal/v1/events", "integration-identity", string(follow), 204)
		var count int64
		if err := tx.Model(&model.Notification{}).Where("user_id = ? AND type = ?", owner, "follow").Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("expected one follow notification, got %d (%v)", count, err)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
