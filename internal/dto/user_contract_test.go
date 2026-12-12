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

func TestPublicProfileIncludesStatsAndAvatarAliases(t *testing.T) {
	payload, err := json.Marshal(UserProfileStatsResponse{
		UserResponse: UserResponse{FullName: "Ada", AvatarURL: "https://cdn.example/ada.png"},
		Stats:        ProfileStats{DiscussionCount: 7},
	})
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		FullName     string       `json:"fullName"`
		AvatarURL    string       `json:"avatarUrl"`
		AvatarURLAlt string       `json:"avatar_url"`
		Stats        ProfileStats `json:"stats"`
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatal(err)
	}
	if result.FullName != "Ada" || result.AvatarURL != "https://cdn.example/ada.png" ||
		result.AvatarURLAlt != result.AvatarURL || result.Stats.DiscussionCount != 7 {
		t.Fatalf("unexpected public profile: %s", payload)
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
