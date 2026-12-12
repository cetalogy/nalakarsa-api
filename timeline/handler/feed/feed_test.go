package feed

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestVisibilityRequiresCurrentRevision(t *testing.T) {
	current := time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)
	public := uuid.New()
	edited := uuid.New()
	hidden := uuid.New()
	publication := uuid.New()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/internal/v1/feed/visible" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer timeline-test-token" {
			t.Error("missing service authorization")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var input visibilityRequest
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("decode visibility request: %v", err)
			return
		}
		if len(input.Items) != 3 {
			t.Errorf("visibility request should only contain three Community items, got %v", input.Items)
		}
		if err := json.NewEncoder(w).Encode(visibilityResponse{Items: []visibleItem{
			{visibilityRef: visibilityRef{Kind: "discussion", ID: public}, UpdatedAt: current},
			{visibilityRef: visibilityRef{Kind: "project", ID: edited}, UpdatedAt: current},
		}}); err != nil {
			t.Errorf("encode visibility response: %v", err)
		}
	}))
	defer server.Close()

	client := newVisibilityClient(server.URL, "timeline-test-token")
	items, err := client.filter(context.Background(), []feedItem{
		{Kind: "project", ID: edited, UpdatedAt: current.Add(-time.Minute)},
		{Kind: "publication", ID: publication},
		{Kind: "discussion", ID: public, UpdatedAt: current.In(time.FixedZone("WIB", 7*60*60))},
		{Kind: "discussion", ID: hidden, UpdatedAt: current},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != publication || items[1].ID != public {
		t.Fatalf("expected only publication and current public discussion in original order, got %+v", items)
	}
}

func TestVisibilityFailsClosedWhenCommunityRejectsToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	client := newVisibilityClient(server.URL, "timeline-test-token")
	items, err := client.filter(context.Background(), []feedItem{{Kind: "discussion", ID: uuid.New()}})
	if err == nil || len(items) != 0 {
		t.Fatalf("unauthorized response must return an error and zero allowed candidates, got %v, %v", items, err)
	}
}

func TestFeedCursorIncludesKindForIdenticalIDAndTime(t *testing.T) {
	original := feedCursor{
		CreatedAt: time.Date(2026, 12, 11, 1, 0, 0, 987654000, time.UTC),
		Kind:      "discussion",
		ID:        uuid.New(),
	}
	cursor, err := decodeCursor(encodeCursor(original))
	if err != nil || cursor != original {
		t.Fatalf("cursor round-trip got %+v, %v", cursor, err)
	}
	original.Kind = "unrecognized"
	if _, err := decodeCursor(encodeCursor(original)); err == nil {
		t.Fatal("invalid kind was accepted in feed cursor")
	}
}
