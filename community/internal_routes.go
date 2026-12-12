package main

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func userStats(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := uuid.Parse(c.Param("id"))
		if err != nil || id == uuid.Nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
			return
		}
		var counts struct {
			ProjectCount    int64 `json:"project_count"`
			DiscussionCount int64 `json:"discussion_count"`
			ConnectionCount int64 `json:"connection_count"`
		}
		if err := db.WithContext(c.Request.Context()).Raw(`
			SELECT
				(SELECT COUNT(*) FROM projects WHERE owner_id = ? AND deleted_at IS NULL) AS project_count,
				(SELECT COUNT(*) FROM discussions WHERE user_id = ? AND deleted_at IS NULL) AS discussion_count,
				(SELECT COUNT(*) FROM connections WHERE status = 'accepted' AND (requester_id = ? OR addressee_id = ?)) AS connection_count`,
			id, id, id, id).Scan(&counts).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read Community counts"})
			return
		}
		c.JSON(http.StatusOK, counts)
	}
}

type feedItem struct {
	Kind      string    `json:"kind"`
	ID        uuid.UUID `json:"id"`
	UpdatedAt time.Time `json:"updated_at"`
}

func visibleFeed(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var request struct {
			Items []feedItem `json:"items" binding:"required,max=50"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Expected an array of up to 50 feed items"})
			return
		}
		grouped := map[string][]uuid.UUID{}
		for _, item := range request.Items {
			if item.ID == uuid.Nil || (item.Kind != "discussion" && item.Kind != "project") {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid feed item"})
				return
			}
			grouped[item.Kind] = append(grouped[item.Kind], item.ID)
		}

		result := make([]feedItem, 0, len(request.Items))
		for kind, ids := range grouped {
			var items []feedItem
			if err := db.WithContext(c.Request.Context()).Table(kind+"s").
				Select("? AS kind, id, updated_at", kind).
				Where("id IN ? AND community_feed_visible(?, visibility, status, deleted_at)", ids, kind).
				Find(&items).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not verify feed visibility"})
				return
			}
			result = append(result, items...)
		}
		c.JSON(http.StatusOK, gin.H{"items": result})
	}
}
