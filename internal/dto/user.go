package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type UserResponse struct {
	ID                  uuid.UUID `json:"id"`
	Email               string    `json:"email"`
	Role                string    `json:"role"`
	FullName            string    `json:"fullName"`
	PrefixTitle         string    `json:"prefixTitle"`
	SuffixTitle         string    `json:"suffixTitle"`
	FirstName           string    `json:"firstName"`
	MiddleName          *string   `json:"middleName"`
	LastName            string    `json:"lastName"`
	Affiliation         string    `json:"affiliation"`
	Location            string    `json:"location"`
	Expertise           string    `json:"expertise"`
	Bio                 string    `json:"bio"`
	Industry            string    `json:"industry"`
	Mission             string    `json:"mission"`
	AvatarURL           string    `json:"avatarUrl"`
	AvatarUrl           string    `json:"-"`
	EmailVerified       bool      `json:"email_verified"`
	ViewCount           int64     `json:"view_count"`
	OnboardingStatus    string    `json:"onboarding_status"`
	OnboardingCompleted bool      `json:"onboarding_completed"`
	CreatedAt           time.Time `json:"created_at"`
}

type userResponseJSON UserResponse

func (u UserResponse) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		userResponseJSON
		AvatarURLSnake string `json:"avatar_url"`
	}{userResponseJSON: userResponseJSON(u), AvatarURLSnake: u.AvatarURL})
}

type UserProfileStatsResponse struct {
	UserResponse
	Stats ProfileStats `json:"stats"`
}

func (u UserProfileStatsResponse) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		userResponseJSON
		AvatarURLSnake string       `json:"avatar_url"`
		Stats          ProfileStats `json:"stats"`
	}{userResponseJSON: userResponseJSON(u.UserResponse), AvatarURLSnake: u.AvatarURL, Stats: u.Stats})
}

type ProfileStats struct {
	ConnectionCount int64 `json:"connection_count"`
	ProjectCount    int64 `json:"project_count"`
	DiscussionCount int64 `json:"discussion_count"`
	ViewCount       int64 `json:"view_count"`
}

type MyProjectsResponse struct {
	Projects []ProjectResponse `json:"projects"`
	Total    int64             `json:"total"`
}

type UserStatsResponse struct {
	ConnectionCount int64 `json:"connection_count"`
	FollowersCount  int64 `json:"followers_count"`
	FollowingCount  int64 `json:"following_count"`
	ProjectCount    int64 `json:"project_count"`
	DiscussionCount int64 `json:"discussion_count"`
	ViewCount       int64 `json:"view_count"`
}

func (u UserStatsResponse) MarshalJSON() ([]byte, error) {
	type alias UserStatsResponse
	return json.Marshal(struct {
		alias
		DiscussionsCount int64 `json:"discussions_count"`
	}{alias: alias(u), DiscussionsCount: u.DiscussionCount})
}

type ToggleFollowResponse struct {
	Message      string    `json:"message"`
	IsFollowing  bool      `json:"isFollowing"`
	TargetUserID uuid.UUID `json:"targetUserId"`
}

type FollowUserItemResponse struct {
	ID          uuid.UUID `json:"id"`
	FullName    string    `json:"fullName"`
	Role        string    `json:"role"`
	Affiliation string    `json:"affiliation"`
	AvatarURL   string    `json:"avatarUrl"`
	AvatarUrl   string    `json:"-"`
	IsFollowing bool      `json:"isFollowing,omitempty"`
}

func (u FollowUserItemResponse) MarshalJSON() ([]byte, error) {
	type alias FollowUserItemResponse
	return json.Marshal(struct {
		alias
		AvatarURLSnake string `json:"avatar_url"`
	}{alias: alias(u), AvatarURLSnake: u.AvatarURL})
}

type UpdateProfileRequest struct {
	FirstName   *string `json:"firstName"`
	MiddleName  *string `json:"middleName"`
	LastName    *string `json:"lastName"`
	FullName    *string `json:"fullName"`
	PrefixTitle *string `json:"prefixTitle"`
	SuffixTitle *string `json:"suffixTitle"`
	Affiliation *string `json:"affiliation"`
	Institution *string `json:"institution"`
	University  *string `json:"university"`
	Location    *string `json:"location"`
	Expertise   *string `json:"expertise"`
	Field       *string `json:"field"`
	Industry    *string `json:"industry"`
	Bio         *string `json:"bio" binding:"max=500"`
	Mission     *string `json:"mission"`
	AvatarURL   *string `json:"avatar_url"`
}

type PaginationResponse struct {
	CurrentPage int   `json:"current_page"`
	TotalPages  int   `json:"total_pages"`
	TotalItems  int64 `json:"total_items"`
	Limit       int   `json:"limit"`
}
type APIResponse struct {
	Data      interface{}         `json:"data,omitempty"`
	Meta      *PaginationResponse `json:"meta,omitempty"`
	Message   string              `json:"message"`
	Timestamp string              `json:"timestamp,omitempty"`
	RequestID string              `json:"request_id,omitempty"`
}
type APIErrorResponse struct {
	Error APIErrorDetail `json:"error"`
}

type APIErrorDetail struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Details   map[string]string `json:"details,omitempty"`
	Timestamp string            `json:"timestamp,omitempty"`
	RequestID string            `json:"request_id,omitempty"`
}
