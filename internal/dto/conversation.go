package dto

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type CreateDirectConversationRequest struct {
	TargetUserID string `json:"target_user_id"`
	RecipientID  string `json:"recipient_id"`
}

type StartChatRequest struct {
	Name string `json:"name" binding:"required"`
	Role string `json:"role" binding:"required"`
}

type ConversationResponse struct {
	ID                 uuid.UUID  `json:"id"`
	Name               string     `json:"name"`
	Role               string     `json:"role"`
	Avatar             string     `json:"avatar"`
	LastMessage        string     `json:"lastMessage"`
	LastMessageText    string     `json:"last_message,omitempty"`
	LastMessagePreview string     `json:"last_message_preview,omitempty"`
	LastMessageTime    *time.Time `json:"last_message_time,omitempty"`
	UnreadCount        int64      `json:"unread_count"`
}

type SendMessageRequest struct {
	ClientMessageID    string `json:"client_message_id"`
	Text               string `json:"text" binding:"max=5000"`
	Body               string `json:"body"`
	AttachmentPath     string `json:"attachment_path" form:"attachment_path"`
	AttachmentName     string `json:"attachment_name" form:"attachment_name"`
	AttachmentMimeType string `json:"attachment_mime_type" form:"attachment_mime_type"`
	AttachmentSize     int64  `json:"attachment_size" form:"attachment_size"`
	AttachmentType     string `json:"attachment_type" form:"attachment_type"`
	AttachmentURL      string `json:"attachment_url" form:"attachment_url"`
	FileURL            string `json:"file_url" form:"file_url"`
}

type AttachmentUploadResponse struct {
	Path     string `json:"path"`
	URL      string `json:"url"`
	Name     string `json:"name"`
	MimeType string `json:"mime_type"`
	Size     int64  `json:"size"`
	Type     string `json:"type"`
}

type MessageResponse struct {
	ID              uuid.UUID           `json:"id"`
	ConversationID  uuid.UUID           `json:"conversation_id,omitempty"`
	SenderID        *uuid.UUID          `json:"sender_id,omitempty"`
	ClientMessageID string              `json:"client_message_id,omitempty"`
	Sender          string              `json:"sender"`
	Text            string              `json:"text"`
	Time            time.Time           `json:"time"`
	TimeLabel       string              `json:"time_label"`
	Status          string              `json:"status"`
	IsRead          bool                `json:"is_read"`
	ReadAt          *time.Time          `json:"read_at,omitempty"`
	Attachment      *AttachmentResponse `json:"attachment,omitempty"`
}

type AttachmentResponse struct {
	Path     string `json:"path"`
	URL      string `json:"url"`
	Name     string `json:"name"`
	MimeType string `json:"mime_type"`
	Size     int64  `json:"size"`
	Type     string `json:"type"`
}

type CursorPaginationResponse struct {
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
}

type GroupChatMemberResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	AvatarURL string    `json:"avatar_url,omitempty"`
}

type GroupChatResponse struct {
	ID              uuid.UUID                 `json:"id"`
	TopicID         *uuid.UUID                `json:"topicId,omitempty"`
	ProjectID       *uuid.UUID                `json:"projectId,omitempty"`
	Title           string                    `json:"title"`
	Badge           string                    `json:"badge"`
	LastMessage     *string                   `json:"lastMessage,omitempty"`
	LastMessageTime *time.Time                `json:"lastMessageTime,omitempty"`
	CreatedAt       time.Time                 `json:"createdAt"`
	Members         []GroupChatMemberResponse `json:"members"`
}

type SendGroupMessageRequest struct {
	ClientMessageID    string `json:"client_message_id" form:"client_message_id"`
	Text               string `json:"text" form:"text"`
	Content            string `json:"content" form:"content"`
	Message            string `json:"message" form:"message"`
	Body               string `json:"body" form:"body"`
	AttachmentPath     string `json:"attachment_path"`
	AttachmentName     string `json:"attachment_name"`
	AttachmentMimeType string `json:"attachment_mime_type"`
	AttachmentSize     int64  `json:"attachment_size"`
	AttachmentType     string `json:"attachment_type"`
	AttachmentURL      string `json:"attachment_url"`
	FileURL            string `json:"file_url"`
}

// NormalizeAttachmentMetadata keeps attachment_type as the short UI category
// (image/file) and stores a MIME value in attachment_mime_type instead.
func NormalizeAttachmentMetadata(mimeType, attachmentType string) (string, string) {
	mimeType = strings.TrimSpace(mimeType)
	attachmentType = strings.TrimSpace(attachmentType)
	if strings.Contains(attachmentType, "/") {
		if mimeType == "" {
			mimeType = attachmentType
		}
		attachmentType = ""
	}
	if attachmentType != "image" && attachmentType != "file" {
		if strings.HasPrefix(strings.ToLower(mimeType), "image/") {
			attachmentType = "image"
		} else if mimeType != "" {
			attachmentType = "file"
		}
	}
	return mimeType, attachmentType
}

func parseAttachmentSize(raw string) (int64, error) {
	value := strings.TrimSpace(strings.ToUpper(raw))
	multiplier := float64(1)
	units := []struct {
		suffix     string
		multiplier float64
	}{
		{"KIB", 1024}, {"KB", 1024},
		{"MIB", 1024 * 1024}, {"MB", 1024 * 1024},
		{"GIB", 1024 * 1024 * 1024}, {"GB", 1024 * 1024 * 1024},
		{"B", 1},
	}
	for _, unit := range units {
		if strings.HasSuffix(value, unit.suffix) {
			value = strings.TrimSpace(strings.TrimSuffix(value, unit.suffix))
			multiplier = unit.multiplier
			break
		}
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, err
	}
	return int64(math.Round(number * multiplier)), nil
}

// UnmarshalJSON keeps the group-message endpoint compatible with clients that
// use camelCase IDs and the older message/body field names.
func (r *SendGroupMessageRequest) UnmarshalJSON(data []byte) error {
	type requestAlias SendGroupMessageRequest
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}

	sizeRaw := fields["attachment_size"]
	if sizeRaw == nil {
		sizeRaw = fields["attachmentSize"]
	}
	delete(fields, "attachment_size")
	delete(fields, "attachmentSize")
	cleanData, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	var decoded requestAlias
	if err := json.Unmarshal(cleanData, &decoded); err != nil {
		return err
	}
	*r = SendGroupMessageRequest(decoded)

	if raw := fields["clientMessageId"]; raw != nil && r.ClientMessageID == "" {
		_ = json.Unmarshal(raw, &r.ClientMessageID)
	}
	if sizeRaw != nil {
		var size int64
		if err := json.Unmarshal(sizeRaw, &size); err != nil {
			var textSize string
			if stringErr := json.Unmarshal(sizeRaw, &textSize); stringErr != nil {
				return err
			}
			parsed, parseErr := parseAttachmentSize(textSize)
			if parseErr != nil {
				return parseErr
			}
			size = parsed
		}
		r.AttachmentSize = size
	}
	return nil
}

type UpdateGroupChatRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type GroupMembersRequest struct {
	MemberIDs []uuid.UUID `json:"memberIds"`
}

type GroupRoleRequest struct {
	Role string `json:"role" binding:"required"`
}

type GroupMessageResponse struct {
	ID              uuid.UUID           `json:"id"`
	ClientMessageID string              `json:"client_message_id,omitempty"`
	GroupChatID     uuid.UUID           `json:"groupChatId"`
	SenderID        *uuid.UUID          `json:"senderId,omitempty"`
	SenderName      string              `json:"senderName,omitempty"`
	SenderRole      string              `json:"senderRole,omitempty"`
	SenderAvatar    string              `json:"senderAvatar,omitempty"`
	IsSystemMessage bool                `json:"isSystemMessage"`
	Content         string              `json:"content"`
	Attachment      *AttachmentResponse `json:"attachment,omitempty"`
	CreatedAt       time.Time           `json:"createdAt"`
}
