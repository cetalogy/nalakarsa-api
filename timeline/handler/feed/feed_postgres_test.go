package feed

import (
	"context"
	"encoding/json"
	"nalakarsa/timeline/database"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"nalakarsa/internal/servicebus"
	"nalakarsa/timeline/model"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestPostgresFeedPaginatesAcrossStaleRowsAndScopesFollowing(t *testing.T) {
	dsn := os.Getenv("TIMELINE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TIMELINE_TEST_DATABASE_URL to run the PostgreSQL timeline test")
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
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	schema := "timeline_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	for _, statement := range []string{
		"CREATE SCHEMA " + schema,
		"SET LOCAL search_path TO " + schema + ", public",
		`CREATE EXTENSION IF NOT EXISTS "uuid-ossp"`,
	} {
		if err := tx.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := database.Migrate(tx); err != nil {
		t.Fatal(err)
	}
	if tx.Migrator().HasColumn("users", "password_hash") || tx.Migrator().HasColumn("users", "email") {
		t.Fatal("Timeline migration included Identity credentials")
	}

	viewer, followed, other := uuid.New(), uuid.New(), uuid.New()
	publishedID, equalID := uuid.New(), uuid.New()
	createdAt := time.Date(2026, time.December, 10, 17, 0, 0, 654321000, time.UTC)
	insert(t, tx, &model.Publication{
		ID: publishedID, OwnerID: followed, PublicationType: "article",
		Status: "PUBLISHED", Title: "publication", CreatedAt: createdAt,
	})
	insert(t, tx, &model.Publication{
		ID: uuid.New(), OwnerID: followed, PublicationType: "article",
		Status: "DRAFT", Title: "draft", CreatedAt: createdAt.Add(time.Second),
	})

	apply := func(kind string, payload any) {
		t.Helper()
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		if err := database.ApplyEvent(tx, servicebus.Event{Kind: kind, Payload: body}); err != nil {
			t.Fatal(err)
		}
	}
	apply("profile.changed.v1", model.ProfileProjection{ID: followed, FullName: "Projected Author"})
	apply("follow.changed.v1", model.FollowProjection{FollowerID: viewer, FollowingID: followed, Following: true})

	publicDiscussion := model.CommunityProjection{ID: equalID, AuthorID: followed, Title: "old revision", UpdatedAt: createdAt.Add(-time.Minute), CreatedAt: createdAt}
	apply("discussion.changed.v1", publicDiscussion)
	publicDiscussion.Title = "discussion"
	publicDiscussion.UpdatedAt = createdAt
	apply("discussion.changed.v1", publicDiscussion)
	apply("project.changed.v1", model.CommunityProjection{ID: equalID, AuthorID: other, Title: "project", UpdatedAt: createdAt, CreatedAt: createdAt})
	private := model.CommunityProjection{ID: uuid.New(), AuthorID: followed, Title: "private", Visibility: "private"}
	apply("discussion.changed.v1", private)
	privateResult := tx.Where("id = ?", private.ID).Find(&model.CommunityProjection{})
	if privateResult.Error != nil {
		t.Fatal(privateResult.Error)
	}
	if privateResult.RowsAffected != 0 {
		t.Fatal("private event persisted in the feed projection")
	}

	for i := 0; i <= feedBatchSize; i++ {
		newer := createdAt.Add(time.Second * time.Duration(i+1))
		apply("discussion.changed.v1", model.CommunityProjection{
			ID: uuid.New(), AuthorID: followed, Title: "stale discussion", CreatedAt: newer, UpdatedAt: newer,
		})
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request visibilityRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode visibility request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var response visibilityResponse
		for _, item := range request.Items {
			if item.ID == equalID {
				response.Items = append(response.Items, visibleItem{visibilityRef: item, UpdatedAt: createdAt})
			}
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("encode visibility response: %v", err)
		}
	}))
	defer server.Close()

	handler := feedHandler{db: tx, visibility: newVisibilityClient(server.URL, "timeline-test-token")}
	ctx := context.Background()
	items, err := handler.page(ctx, viewer, false, feedCursor{}, 2)
	if err != nil || len(items) != 3 || items[0].ID != publishedID || items[0].AuthorName != "Projected Author" ||
		items[1].Kind != "project" || items[2].Kind != "discussion" || items[2].Title != "discussion" {
		t.Fatalf("expected publication, project and discussion lookahead, got %+v, %v", items, err)
	}
	next, err := handler.page(ctx, viewer, false, items[1].cursor(), 2)
	if err != nil || len(next) != 1 || next[0].ID != equalID || next[0].Kind != "discussion" {
		t.Fatalf("same-date and same-ID discussion disappeared after project cursor: %+v, %v", next, err)
	}

	following, err := handler.page(ctx, viewer, true, feedCursor{}, 2)
	if err != nil || len(following) != 2 || following[0].ID != publishedID || following[1].Kind != "discussion" {
		t.Fatalf("following should only contain the followed author's publication and discussion, got %+v, %v", following, err)
	}
	apply("follow.changed.v1", model.FollowProjection{FollowerID: viewer, FollowingID: followed, Following: false})
	following, err = handler.page(ctx, viewer, true, feedCursor{}, 2)
	if err != nil || len(following) != 0 {
		t.Fatalf("unfollowed author remained in feed: %+v, %v", following, err)
	}

	server.Close()
	degraded, err := handler.page(ctx, viewer, false, feedCursor{}, 2)
	if err != nil || len(degraded) != 1 || degraded[0].ID != publishedID {
		t.Fatalf("expected publication-only feed when Community is down, got %+v, %v", degraded, err)
	}
}

func insert(t *testing.T, tx *gorm.DB, record any) {
	t.Helper()
	if err := tx.Create(record).Error; err != nil {
		t.Fatal(err)
	}
}
