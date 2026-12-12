package discussionhandler

import (
	"net/http"
	"strings"

	discussionservice "nalakarsa/community/service/discussion"
	"nalakarsa/internal/dto"
	"nalakarsa/internal/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type DiscussionHandler struct {
	discService discussionservice.DiscussionService
}

func NewDiscussionHandler(discService discussionservice.DiscussionService) *DiscussionHandler {
	return &DiscussionHandler{discService: discService}
}
func getCurrentUserID(c *gin.Context) *uuid.UUID {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		return nil
	}
	uid, ok := userIDInterface.(uuid.UUID)
	if !ok {
		return nil
	}
	return &uid
}

func (h *DiscussionHandler) Create(c *gin.Context) {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID := userIDInterface.(uuid.UUID)

	var req dto.CreateDiscussionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	id, err := h.discService.Create(userID, req)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusInternalServerError, err.Error())
		return
	}

	disc, err := h.discService.GetByID(id, &userID)
	if err != nil {
		utils.JSONResponse(c, http.StatusCreated, "Discussion topic created successfully", gin.H{"id": id}, nil)
		return
	}

	utils.JSONResponse(c, http.StatusCreated, "Discussion topic created successfully", disc, nil)
}

func (h *DiscussionHandler) GetByID(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid discussion ID format")
		return
	}

	currentUserID := getCurrentUserID(c)

	disc, err := h.discService.GetByID(id, currentUserID)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusNotFound, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Discussion topic retrieved successfully", disc, nil)
}

func (h *DiscussionHandler) GetReplies(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid discussion ID format")
		return
	}

	page, limit := utils.ParsePaginationRequest(c)
	replies, total, err := h.discService.ListReplies(id, page, limit, getCurrentUserID(c))
	if err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "discussion not found" {
			statusCode = http.StatusNotFound
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	totalPages := int((total + int64(limit) - 1) / int64(limit))
	if totalPages == 0 {
		totalPages = 1
	}

	utils.JSONResponse(c, http.StatusOK, "Discussion replies retrieved successfully", replies, &dto.PaginationResponse{
		CurrentPage: page,
		TotalPages:  totalPages,
		TotalItems:  total,
		Limit:       limit,
	})
}

func (h *DiscussionHandler) List(c *gin.Context) {
	search := c.Query("q")
	if search == "" {
		search = c.Query("search")
	}
	category := c.Query("category")
	role := c.Query("role")
	sort := c.Query("sort")
	scope := strings.ToLower(strings.TrimSpace(c.Query("scope")))
	page, limit := utils.ParsePaginationRequest(c)

	currentUserID := getCurrentUserID(c)
	var ownerID *uuid.UUID
	if isMyTopicsScope(scope, c.Query("mine")) {
		if currentUserID == nil {
			utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Authentication is required for scope=my_topics")
			return
		}
		ownerID = currentUserID
	}

	discs, total, err := h.discService.List(search, category, role, sort, page, limit, currentUserID, ownerID)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusInternalServerError, err.Error())
		return
	}

	totalPages := int((total + int64(limit) - 1) / int64(limit))
	if totalPages == 0 {
		totalPages = 1
	}

	pagination := &dto.PaginationResponse{
		CurrentPage: page,
		TotalPages:  totalPages,
		TotalItems:  total,
		Limit:       limit,
	}

	utils.JSONResponse(c, http.StatusOK, "Discussions list retrieved successfully", discs, pagination)
}

func isMyTopicsScope(scope, mine string) bool {
	return scope == "my_topics" || scope == "mine" || strings.EqualFold(strings.TrimSpace(mine), "true")
}

func (h *DiscussionHandler) Update(c *gin.Context) {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID := userIDInterface.(uuid.UUID)

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid discussion ID format")
		return
	}

	var req dto.UpdateDiscussionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	if err := h.discService.Update(userID, id, req); err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "discussion not found" {
			statusCode = http.StatusNotFound
		} else if err.Error() == "unauthorized to update this discussion" {
			statusCode = http.StatusForbidden
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	disc, err := h.discService.GetByID(id, &userID)
	if err != nil {
		utils.JSONResponse(c, http.StatusOK, "Discussion topic updated successfully", gin.H{"id": id}, nil)
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Discussion topic updated successfully", disc, nil)
}

func (h *DiscussionHandler) Delete(c *gin.Context) {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID := userIDInterface.(uuid.UUID)

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid discussion ID format")
		return
	}

	if err := h.discService.Delete(userID, id); err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "discussion not found" {
			statusCode = http.StatusNotFound
		} else if err.Error() == "unauthorized to delete this discussion" {
			statusCode = http.StatusForbidden
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Discussion topic deleted successfully", gin.H{"id": id, "deleted": true}, nil)
}

func (h *DiscussionHandler) AddReply(c *gin.Context) {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID := userIDInterface.(uuid.UUID)

	idStr := c.Param("id")
	discussionID, err := uuid.Parse(idStr)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid discussion ID format")
		return
	}

	var req dto.CreateReplyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	reply, err := h.discService.AddReply(userID, discussionID, req)
	if err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "discussion not found" || err.Error() == "reply not found" {
			statusCode = http.StatusNotFound
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusCreated, "Reply added successfully", reply, nil)
}

func (h *DiscussionHandler) DeleteReply(c *gin.Context) {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID := userIDInterface.(uuid.UUID)

	replyIDStr := c.Param("reply_id")
	replyID, err := uuid.Parse(replyIDStr)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid reply ID format")
		return
	}

	discussionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid discussion ID format")
		return
	}

	if err := h.discService.DeleteReply(userID, discussionID, replyID); err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "reply not found" || err.Error() == "discussion not found" {
			statusCode = http.StatusNotFound
		} else if err.Error() == "unauthorized to delete this reply" {
			statusCode = http.StatusForbidden
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Reply deleted successfully", gin.H{"id": replyID, "deleted": true}, nil)
}

func (h *DiscussionHandler) Vote(c *gin.Context) {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID := userIDInterface.(uuid.UUID)

	idStr := c.Param("id")
	discussionID, err := uuid.Parse(idStr)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid discussion ID format")
		return
	}

	if err := h.discService.Vote(userID, discussionID); err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "discussion not found" {
			statusCode = http.StatusNotFound
		} else if err.Error() == "already upvoted this discussion" {
			statusCode = http.StatusConflict
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	disc, err := h.discService.GetByID(discussionID, &userID)
	if err != nil {
		utils.JSONResponse(c, http.StatusOK, "Upvoted successfully", gin.H{"discussion_id": discussionID, "upvote_count": 0, "has_upvoted": true}, nil)
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Upvoted successfully", gin.H{
		"discussion_id": discussionID,
		"upvote_count":  disc.UpvoteCount,
		"has_upvoted":   true,
	}, nil)
}

func (h *DiscussionHandler) Unvote(c *gin.Context) {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID := userIDInterface.(uuid.UUID)

	idStr := c.Param("id")
	discussionID, err := uuid.Parse(idStr)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid discussion ID format")
		return
	}

	if err := h.discService.Unvote(userID, discussionID); err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "discussion not found" {
			statusCode = http.StatusNotFound
		} else if err.Error() == "upvote not found" {
			statusCode = http.StatusConflict
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	disc, err := h.discService.GetByID(discussionID, &userID)
	if err != nil {
		utils.JSONResponse(c, http.StatusOK, "Upvote removed successfully", gin.H{"discussion_id": discussionID, "upvote_count": 0, "has_upvoted": false}, nil)
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Upvote removed successfully", gin.H{
		"discussion_id": discussionID,
		"upvote_count":  disc.UpvoteCount,
		"has_upvoted":   false,
	}, nil)
}

func (h *DiscussionHandler) MarkCollaboration(c *gin.Context) {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID := userIDInterface.(uuid.UUID)

	idStr := c.Param("id")
	discussionID, err := uuid.Parse(idStr)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid discussion ID format")
		return
	}

	if err := h.discService.MarkCollaboration(userID, discussionID); err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "discussion not found" {
			statusCode = http.StatusNotFound
		} else if err.Error() == "unauthorized to update this discussion" {
			statusCode = http.StatusForbidden
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}
	disc, err := h.discService.GetByID(discussionID, &userID)
	if err != nil {
		utils.JSONResponse(c, http.StatusOK, "Marked as collaboration", nil, nil)
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Discussion marked as collaboration", disc, nil)
}
