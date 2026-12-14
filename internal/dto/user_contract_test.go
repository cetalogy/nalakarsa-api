package dto

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestUserResponsesExposeAvatarURLForBothFEConventions(t *testing.T) {
	payload, err := json.Marshal(UserResponse{ID: uuid.New(), AvatarURL: "https://cdn.example/avatar.png"})
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]interface{}
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatal(err)
	}
	if result["avatarUrl"] != "https://cdn.example/avatar.png" {
		t.Fatalf("avatarUrl = %v", result["avatarUrl"])
	}
	if result["avatar_url"] != "https://cdn.example/avatar.png" {
		t.Fatalf("avatar_url = %v", result["avatar_url"])
	}
}

func TestUserStatsExposePluralDiscussionCountForFE(t *testing.T) {
	payload, err := json.Marshal(UserStatsResponse{DiscussionCount: 7})
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]interface{}
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatal(err)
	}
	if result["discussions_count"] != float64(7) {
		t.Fatalf("discussions_count = %v", result["discussions_count"])
	}
}

func TestFollowUserItemExposesSnakeCaseAvatarURL(t *testing.T) {
	payload, err := json.Marshal(FollowUserItemResponse{ID: uuid.New(), AvatarURL: "https://cdn.example/avatar.png"})
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]interface{}
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatal(err)
	}
	if result["avatar_url"] != "https://cdn.example/avatar.png" {
		t.Fatalf("avatar_url = %v", result["avatar_url"])
	}
}
