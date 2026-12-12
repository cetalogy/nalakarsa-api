package projecthandler

import (
	"net/http"
	"strings"

	projectservice "nalakarsa/community/service/project"
	"nalakarsa/internal/dto"
	"nalakarsa/internal/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ProjectHandler struct {
	projService projectservice.ProjectService
}

func NewProjectHandler(projService projectservice.ProjectService) *ProjectHandler {
	return &ProjectHandler{projService: projService}
}

func (h *ProjectHandler) Create(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	var req dto.CreateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	id, err := h.projService.Create(userID, req)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusInternalServerError, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusCreated, "Project created successfully", gin.H{"id": id}, nil)
}

func (h *ProjectHandler) CreateFromDiscussion(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)

	var req dto.CreateCollaborationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}
	if req.DiscussionID == uuid.Nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "discussion ID is required")
		return
	}

	id, err := h.projService.CreateFromDiscussion(userID, req.DiscussionID)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusInternalServerError, err.Error())
		return
	}
	project, err := h.projService.GetByID(id, projectViewer(c))
	if err != nil {
		utils.JSONResponse(c, http.StatusCreated, "Project created from discussion", gin.H{"id": id}, nil)
		return
	}

	utils.JSONResponse(c, http.StatusCreated, "Project created from discussion successfully", project.ProjectResponse, nil)
}

func (h *ProjectHandler) InviteFromDiscussion(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var req dto.InviteCollaborationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}
	project, err := h.projService.InviteFromDiscussion(userID, req)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "only the discussion owner") {
			status = http.StatusForbidden
		}
		if strings.Contains(err.Error(), "not found") {
			status = http.StatusNotFound
		}
		utils.ErrorJSONResponseWithMessage(c, status, err.Error())
		return
	}
	utils.JSONResponse(c, http.StatusCreated, "Private collaboration project created successfully", project, nil)
}

func (h *ProjectHandler) AddProjectMembers(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	projectID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid project ID format")
		return
	}
	var req dto.AddProjectMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}
	if err := h.projService.AddProjectMembers(userID, projectID, req); err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "only the project initiator") {
			status = http.StatusForbidden
		}
		if strings.Contains(err.Error(), "not found") {
			status = http.StatusNotFound
		}
		utils.ErrorJSONResponseWithMessage(c, status, err.Error())
		return
	}
	utils.JSONResponse(c, http.StatusOK, "Project members updated successfully", gin.H{"project_id": projectID}, nil)
}

func (h *ProjectHandler) GetByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid project ID format")
		return
	}

	project, err := h.projService.GetByID(id, projectViewer(c))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusNotFound, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Project retrieved successfully", project, nil)
}

func (h *ProjectHandler) List(c *gin.Context) {
	search := c.Query("q")
	if search == "" {
		search = c.Query("search")
	}
	status := c.Query("status")
	category := c.Query("category")
	page, limit := utils.ParsePaginationRequest(c)

	projects, total, err := h.projService.List(search, status, category, page, limit)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusInternalServerError, err.Error())
		return
	}

	totalPages := int((total + int64(limit) - 1) / int64(limit))
	if totalPages == 0 {
		totalPages = 1
	}

	utils.JSONResponse(c, http.StatusOK, "Projects list retrieved successfully", projects, &dto.PaginationResponse{
		CurrentPage: page, TotalPages: totalPages, TotalItems: total, Limit: limit,
	})
}

func (h *ProjectHandler) Update(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid project ID format")
		return
	}

	var req dto.UpdateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	if err := h.projService.Update(userID, id, req); err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "project not found" {
			statusCode = http.StatusNotFound
		} else if err.Error() == "unauthorized to update this project" {
			statusCode = http.StatusForbidden
		} else if strings.Contains(err.Error(), "visibility must") {
			statusCode = http.StatusBadRequest
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	project, err := h.projService.GetByID(id, projectViewer(c))
	if err != nil {
		utils.JSONResponse(c, http.StatusOK, "Project updated successfully", gin.H{"id": id}, nil)
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Project updated successfully", project, nil)
}

func (h *ProjectHandler) Delete(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid project ID format")
		return
	}

	if err := h.projService.Delete(userID, id); err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "project not found" {
			statusCode = http.StatusNotFound
		} else if err.Error() == "unauthorized to delete this project" {
			statusCode = http.StatusForbidden
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Project deleted successfully", nil, nil)
}

func (h *ProjectHandler) Apply(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid project ID format")
		return
	}

	var req dto.ApplyProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	appID, err := h.projService.Apply(userID, id, req)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusCreated, "Application submitted successfully", gin.H{"id": appID}, nil)
}

func (h *ProjectHandler) ListApplications(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid project ID format")
		return
	}

	apps, err := h.projService.ListApplications(userID, id)
	if err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "project not found" {
			statusCode = http.StatusNotFound
		} else if err.Error() == "unauthorized to view applications for this project" {
			statusCode = http.StatusForbidden
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Applications retrieved successfully", apps, nil)
}

func (h *ProjectHandler) UpdateApplicationStatus(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid project ID format")
		return
	}
	appID, err := uuid.Parse(c.Param("applicationId"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid application ID format")
		return
	}

	var req dto.UpdateApplicationStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	if err := h.projService.UpdateApplicationStatus(userID, id, appID, req); err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Application status updated successfully", nil, nil)
}

func (h *ProjectHandler) ListMembers(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid project ID format")
		return
	}

	members, err := h.projService.ListMembers(id, projectViewer(c))
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "project not found" {
			status = http.StatusNotFound
		}
		utils.ErrorJSONResponseWithMessage(c, status, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Members retrieved successfully", members, nil)
}

func (h *ProjectHandler) CreateMilestone(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid project ID format")
		return
	}

	var req dto.CreateMilestoneRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	msID, err := h.projService.CreateMilestone(userID, id, req)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusCreated, "Milestone created successfully", gin.H{"id": msID}, nil)
}

func (h *ProjectHandler) UpdateMilestone(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid project ID format")
		return
	}
	msID, err := uuid.Parse(c.Param("milestoneId"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid milestone ID format")
		return
	}

	var req dto.UpdateMilestoneRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	if err := h.projService.UpdateMilestone(userID, id, msID, req); err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Milestone updated successfully", nil, nil)
}

func (h *ProjectHandler) SubmitCollabRequest(c *gin.Context) {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID := userIDInterface.(uuid.UUID)

	var req dto.SubmitCollaborationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	h.submitCollabRequest(c, userID, req)
}

func (h *ProjectHandler) submitCollabRequest(c *gin.Context, userID uuid.UUID, req dto.SubmitCollaborationRequest) {
	if req.DiscussionID == nil {
		req.DiscussionID = req.DiscussionIDSnake
	}
	if req.ProjectID == nil {
		req.ProjectID = req.ProjectIDSnake
	}
	if req.ProposedContribution == "" {
		req.ProposedContribution = req.ProposedContributionSnake
	}
	if strings.TrimSpace(req.ProposedContribution) == "" {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "proposed_contribution is required")
		return
	}
	res, err := h.projService.SubmitCollabRequest(userID, req)
	if err != nil {
		statusCode := http.StatusBadRequest
		if err.Error() == "discussion topic not found" || err.Error() == "project not found" {
			statusCode = http.StatusNotFound
		} else if err.Error() == "you already have a pending collaboration request for this topic/project" {
			statusCode = http.StatusConflict
		} else if strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "completed") {
			statusCode = http.StatusForbidden
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusCreated, "Collaboration request submitted successfully", res, nil)
}

// SubmitDiscussionCollabRequest keeps the FE discussion-oriented contract while
// reusing the existing collaboration request service.
func (h *ProjectHandler) SubmitDiscussionCollabRequest(c *gin.Context) {
	discussionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid discussion ID format")
		return
	}
	var req dto.SubmitCollaborationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}
	req.DiscussionID = &discussionID
	userID, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	h.submitCollabRequest(c, userID.(uuid.UUID), req)
}

func (h *ProjectHandler) ListCollabRequests(c *gin.Context) {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID := userIDInterface.(uuid.UUID)

	requests, err := h.projService.ListCollabRequests(userID)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusInternalServerError, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Collaboration requests retrieved successfully", requests, nil)
}

func (h *ProjectHandler) ApproveCollabRequest(c *gin.Context) {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID := userIDInterface.(uuid.UUID)

	reqIDStr := c.Param("id")
	requestID, err := uuid.Parse(reqIDStr)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid collaboration request ID format")
		return
	}
	var req dto.ApproveCollaborationRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			utils.ValidationErrorResponse(c, err)
			return
		}
	}
	res, err := h.projService.ApproveCollabRequest(requestID, userID, req)
	if err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "collaboration request not found" {
			statusCode = http.StatusNotFound
		} else if err.Error() == "only project/topic initiator can approve collaboration requests" {
			statusCode = http.StatusForbidden
		} else if err.Error() == "collaboration request has already been processed" {
			statusCode = http.StatusConflict
		} else if strings.Contains(err.Error(), "visibility must") {
			statusCode = http.StatusBadRequest
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Collaboration request approved successfully", res, nil)
}

func (h *ProjectHandler) WithdrawCollabRequest(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	requestID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid collaboration request ID format")
		return
	}
	if err := h.projService.WithdrawCollabRequest(requestID, userID.(uuid.UUID)); err != nil {
		status := http.StatusBadRequest
		if err.Error() == "collaboration request not found" {
			status = http.StatusNotFound
		} else if err.Error() == "only the applicant can withdraw this collaboration request" {
			status = http.StatusForbidden
		}
		utils.ErrorJSONResponseWithMessage(c, status, err.Error())
		return
	}
	utils.JSONResponse(c, http.StatusOK, "Collaboration request withdrawn successfully", nil, nil)
}

func (h *ProjectHandler) RejectCollabRequest(c *gin.Context) {
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID := userIDInterface.(uuid.UUID)

	reqIDStr := c.Param("id")
	requestID, err := uuid.Parse(reqIDStr)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, "Invalid collaboration request ID format")
		return
	}
	var req dto.RejectCollaborationRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			utils.ValidationErrorResponse(c, err)
			return
		}
	}
	_ = req

	res, err := h.projService.RejectCollabRequest(requestID, userID, req.Reason)
	if err != nil {
		statusCode := http.StatusInternalServerError
		if err.Error() == "collaboration request not found" {
			statusCode = http.StatusNotFound
		} else if err.Error() == "only project/topic initiator can reject collaboration requests" {
			statusCode = http.StatusForbidden
		} else if err.Error() == "collaboration request has already been processed" {
			statusCode = http.StatusConflict
		}
		utils.ErrorJSONResponseWithMessage(c, statusCode, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Collaboration request rejected successfully", res, nil)
}

func projectViewer(c *gin.Context) *uuid.UUID {
	value, exists := c.Get("user_id")
	id, ok := value.(uuid.UUID)
	if !exists || !ok {
		return nil
	}
	return &id
}

func (h *ProjectHandler) GetMyProjects(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	projects, err := h.projService.GetMyProjects(userID)
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusInternalServerError, "Could not retrieve projects")
		return
	}
	utils.JSONResponse(c, http.StatusOK, "My projects retrieved successfully", projects, nil)
}
