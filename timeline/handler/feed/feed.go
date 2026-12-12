package feed

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nalakarsa/internal/dto"
	"nalakarsa/internal/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	publicationKind = "publication"
	discussionKind  = "discussion"
	projectKind     = "project"
	feedBatchSize   = 50
)

type feedCursor struct {
	CreatedAt time.Time `json:"created_at"`
	Kind      string    `json:"kind"`
	ID        uuid.UUID `json:"id"`
}

type feedItem struct {
	Kind            string    `json:"kind"`
	ID              uuid.UUID `json:"id"`
	AuthorID        uuid.UUID `json:"author_id"`
	Title           string    `json:"title"`
	Summary         string    `json:"summary"`
	Category        string    `json:"category"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"-"`
	AuthorName      string    `json:"author_name,omitempty"`
	AuthorAvatarURL string    `json:"author_avatar_url,omitempty"`
}

func (item feedItem) cursor() feedCursor {
	return feedCursor{CreatedAt: item.CreatedAt, Kind: item.Kind, ID: item.ID}
}

func encodeCursor(cursor feedCursor) string {
	data, _ := json.Marshal(cursor)
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeCursor(value string) (feedCursor, error) {
	if value == "" {
		return feedCursor{}, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return feedCursor{}, errors.New("invalid cursor")
	}
	var cursor feedCursor
	if err := json.Unmarshal(data, &cursor); err != nil || cursor.CreatedAt.IsZero() || cursor.ID == uuid.Nil {
		return feedCursor{}, errors.New("invalid cursor")
	}
	switch cursor.Kind {
	case publicationKind, discussionKind, projectKind:
		return cursor, nil
	default:
		return feedCursor{}, errors.New("invalid cursor")
	}
}

type feedHandler struct {
	db         *gorm.DB
	visibility visibilityClient
}

func RegisterFeed(protected *gin.RouterGroup, db *gorm.DB, communityURL, token string) {
	handler := feedHandler{db: db, visibility: newVisibilityClient(communityURL, token)}
	protected.GET("/feed", handler.get)
}

func (h feedHandler) get(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	scope := strings.TrimSpace(c.Query("scope"))
	switch scope {
	case "", "for_you", "following":
	default:
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "scope must be either for_you or following")
		return
	}

	limit := 12
	if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		limit = min(parsed, 50)
	}

	cursor, err := decodeCursor(c.Query("cursor"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	viewerID := c.MustGet("user_id").(uuid.UUID)
	items, err := h.page(c.Request.Context(), viewerID, scope == "following", cursor, limit)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusInternalServerError, "could not load feed")
		return
	}
	meta := dto.PublicationFeedMeta{Limit: limit}
	if len(items) > limit {
		items = items[:limit]
		next := encodeCursor(items[len(items)-1].cursor())
		meta.HasMore = true
		meta.NextCursor = &next
	}
	c.JSON(http.StatusOK, gin.H{"data": items, "meta": meta})
}

func (h feedHandler) page(ctx context.Context, viewerID uuid.UUID, following bool, start feedCursor, limit int) ([]feedItem, error) {
	verificationCtx, cancel := context.WithTimeout(ctx, communityVisibilityTimeout)
	defer cancel()

	cursor := start
	items := make([]feedItem, 0, limit+1)
	for {
		candidates, err := h.candidates(ctx, viewerID, following, cursor, true, feedBatchSize)
		if err != nil {
			return nil, err
		}
		visible, err := h.visibility.filter(verificationCtx, candidates)
		if err != nil {
			// Restart from the input cursor so every result on this page uses
			// the same policy when Community cannot be reached or authenticated.
			return h.candidates(ctx, viewerID, following, start, false, limit+1)
		}
		items = append(items, visible...)
		if len(items) > limit || len(candidates) < feedBatchSize {
			return items, nil
		}
		cursor = candidates[len(candidates)-1].cursor()
	}
}

func (h feedHandler) candidates(ctx context.Context, viewerID uuid.UUID, following bool, cursor feedCursor, includeCommunity bool, limit int) ([]feedItem, error) {
	query := `
		SELECT candidate.*, COALESCE(author.full_name, '') AS author_name, COALESCE(author.avatar_url, '') AS author_avatar_url
		FROM (
			SELECT 'publication'::text AS kind, id, owner_id AS author_id, title, summary, category, status, created_at, updated_at
			FROM publications WHERE status = 'PUBLISHED'
			UNION ALL
			SELECT kind, id, author_id, title, summary, category, status, created_at, updated_at
			FROM community_feed_items WHERE ?
		) AS candidate
		LEFT JOIN users AS author ON author.id = candidate.author_id AND author.deleted_at IS NULL
		WHERE (? OR EXISTS (
			SELECT 1 FROM user_followers
			WHERE follower_id = ? AND following_id = candidate.author_id
		))`
	args := []any{includeCommunity, !following, viewerID}
	if cursor.ID != uuid.Nil {
		query += ` AND (candidate.created_at, candidate.kind, candidate.id) < (?, ?, ?)`
		args = append(args, cursor.CreatedAt, cursor.Kind, cursor.ID)
	}
	query += ` ORDER BY candidate.created_at DESC, candidate.kind DESC, candidate.id DESC LIMIT ?`
	args = append(args, limit)

	items := make([]feedItem, 0, limit)
	err := h.db.WithContext(ctx).Raw(query, args...).Scan(&items).Error
	return items, err
}
