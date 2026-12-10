package dto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type StringOrArray string

func (v *StringOrArray) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*v = ""
		return nil
	}

	var value string
	if data[0] == '"' {
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		*v = StringOrArray(value)
		return nil
	}

	var values []string
	if data[0] != '[' {
		return fmt.Errorf("expected string or array of strings")
	}
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	cleaned := make([]string, 0, len(values))
	for _, item := range values {
		if item = strings.TrimSpace(item); item != "" {
			cleaned = append(cleaned, item)
		}
	}
	*v = StringOrArray(strings.Join(cleaned, ", "))
	return nil
}

type CreateDiscussionRequest struct {
	Title          string        `json:"title" binding:"required,min=1"`
	Description    string        `json:"description"`
	Excerpt        string        `json:"excerpt"`
	Background     string        `json:"background"`
	Objective      string        `json:"objective"`
	ExpectedOutput string        `json:"expected_output"`
	MediaURL       string        `json:"media_url"`
	AssetURL       string        `json:"asset_url"`
	ImageURL       string        `json:"image_url"`
	TopicID        *uuid.UUID    `json:"topic_id"`
	Category       string        `json:"category" binding:"required"`
	Visibility     string        `json:"visibility"`
	Tags           StringOrArray `json:"tags"`
}

func (r *CreateDiscussionRequest) GetDescription() string {
	if r.Description != "" {
		return r.Description
	}
	if r.Background != "" {
		return r.Background
	}
	return r.Excerpt
}

func (r *CreateDiscussionRequest) GetMediaURL() string {
	if strings.TrimSpace(r.MediaURL) != "" {
		return strings.TrimSpace(r.MediaURL)
	}
	if strings.TrimSpace(r.AssetURL) != "" {
		return strings.TrimSpace(r.AssetURL)
	}
	return strings.TrimSpace(r.ImageURL)
}

type UpdateDiscussionRequest struct {
	Title          string         `json:"title"`
	Description    string         `json:"description"`
	Excerpt        string         `json:"excerpt"`
	Background     string         `json:"background"`
	Objective      string         `json:"objective"`
	ExpectedOutput string         `json:"expected_output"`
	MediaURL       string         `json:"media_url"`
	AssetURL       string         `json:"asset_url"`
	ImageURL       string         `json:"image_url"`
	TopicID        *uuid.UUID     `json:"topic_id"`
	Category       string         `json:"category"`
	Visibility     string         `json:"visibility"`
	Tags           *StringOrArray `json:"tags"`
	Status         string         `json:"status" binding:"omitempty,oneof=open resolved closed"`
}

func (r *UpdateDiscussionRequest) GetDescription() string {
	if r.Description != "" {
		return r.Description
	}
	if r.Background != "" {
		return r.Background
	}
	return r.Excerpt
}

func (r *UpdateDiscussionRequest) GetMediaURL() string {
	if strings.TrimSpace(r.MediaURL) != "" {
		return strings.TrimSpace(r.MediaURL)
	}
	if strings.TrimSpace(r.AssetURL) != "" {
		return strings.TrimSpace(r.AssetURL)
	}
	return strings.TrimSpace(r.ImageURL)
}

type DiscussionCreator struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	FullName    string    `json:"fullName"`
	PrefixTitle string    `json:"prefixTitle"`
	SuffixTitle string    `json:"suffixTitle"`
	Role        string    `json:"role"`
	AvatarURL   string    `json:"avatarUrl"`
	AvatarUrl   string    `json:"avatar_url"`
}

type DiscussionReplyResponse struct {
	ID        uuid.UUID         `json:"id"`
	Content   string            `json:"content"`
	ParentID  *uuid.UUID        `json:"parent_id,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
	Creator   DiscussionCreator `json:"creator"`
}

type DiscussionRepliesData struct {
	DiscussionID uuid.UUID                 `json:"discussion_id"`
	TopicTitle   string                    `json:"topic_title"`
	TotalReplies int64                     `json:"total_replies"`
	Replies      []DiscussionReplyResponse `json:"replies"`
}

type DiscussionResponse struct {
	ID                     uuid.UUID         `json:"id"`
	Title                  string            `json:"title"`
	Description            string            `json:"description"`
	Background             string            `json:"background"`
	Objective              string            `json:"objective"`
	ExpectedOutput         string            `json:"expected_output"`
	MediaURL               string            `json:"media_url"`
	TopicID                *uuid.UUID        `json:"topic_id"`
	Excerpt                string            `json:"excerpt,omitempty"`
	Category               string            `json:"category"`
	Tags                   []string          `json:"tags"`
	Status                 string            `json:"status"`
	Visibility             string            `json:"visibility"`
	IsInCollaboration      bool              `json:"isInCollaboration"`
	IsInCollaborationSnake bool              `json:"is_in_collaboration"`
	HasActiveCollaboration bool              `json:"has_active_collaboration"`
	CollaborationStatus    string            `json:"collaboration_status"`
	CollaborationID        *uuid.UUID        `json:"collaboration_id,omitempty"`
	Replies                int64             `json:"replies"`
	RepliesCount           int64             `json:"replies_count"`
	UpvoteCount            int64             `json:"upvote_count"`
	HasUpvoted             bool              `json:"has_upvoted"`
	Time                   time.Time         `json:"time"`
	CreatedAt              time.Time         `json:"createdAt"`
	UpdatedAt              time.Time         `json:"updated_at"`
	AuthorID               uuid.UUID         `json:"author_id"`
	Author                 string            `json:"author"`
	PrefixTitle            string            `json:"prefixTitle"`
	SuffixTitle            string            `json:"suffixTitle"`
	Role                   string            `json:"role"`
	AvatarURL              string            `json:"avatarUrl"`
	AvatarUrl              string            `json:"avatar_url"`
	SourceDiscussionID     *uuid.UUID        `json:"sourceDiscussionId"`
	Creator                DiscussionCreator `json:"creator"`
}

type DiscussionDetailResponse struct {
	ID                     uuid.UUID                 `json:"id"`
	Title                  string                    `json:"title"`
	Description            string                    `json:"description"`
	Background             string                    `json:"background"`
	Objective              string                    `json:"objective"`
	ExpectedOutput         string                    `json:"expected_output"`
	MediaURL               string                    `json:"media_url"`
	TopicID                *uuid.UUID                `json:"topic_id"`
	Excerpt                string                    `json:"excerpt,omitempty"`
	Category               string                    `json:"category"`
	Tags                   []string                  `json:"tags"`
	Status                 string                    `json:"status"`
	Visibility             string                    `json:"visibility"`
	IsInCollaboration      bool                      `json:"isInCollaboration"`
	IsInCollaborationSnake bool                      `json:"is_in_collaboration"`
	HasActiveCollaboration bool                      `json:"has_active_collaboration"`
	CollaborationStatus    string                    `json:"collaboration_status"`
	CollaborationID        *uuid.UUID                `json:"collaboration_id,omitempty"`
	Replies                int64                     `json:"replies"`
	RepliesCount           int64                     `json:"replies_count"`
	UpvoteCount            int64                     `json:"upvote_count"`
	HasUpvoted             bool                      `json:"has_upvoted"`
	Time                   time.Time                 `json:"time"`
	CreatedAt              time.Time                 `json:"createdAt"`
	UpdatedAt              time.Time                 `json:"updated_at"`
	AuthorID               uuid.UUID                 `json:"author_id"`
	Author                 string                    `json:"author"`
	PrefixTitle            string                    `json:"prefixTitle"`
	SuffixTitle            string                    `json:"suffixTitle"`
	Role                   string                    `json:"role"`
	AvatarURL              string                    `json:"avatarUrl"`
	AvatarUrl              string                    `json:"avatar_url"`
	SourceDiscussionID     *uuid.UUID                `json:"sourceDiscussionId"`
	Creator                DiscussionCreator         `json:"creator"`
	RepliesList            []DiscussionReplyResponse `json:"repliesList"`
}

type CreateReplyRequest struct {
	Content  string     `json:"content" binding:"required,min=1"`
	ParentID *uuid.UUID `json:"parent_id"`
}
