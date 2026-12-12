package projectroutes

import (
	"nalakarsa/community/handler/project"
	"nalakarsa/internal/config"
	"nalakarsa/internal/middleware"

	"github.com/gin-gonic/gin"
)

func RegisterRoutes(public *gin.RouterGroup, protected *gin.RouterGroup, h *projecthandler.ProjectHandler, cfg *config.Config) {
	optionalAuth := middleware.OptionalAuthMiddleware(cfg)
	projects := public.Group("/projects")
	projects.GET("", h.List)
	projects.GET("/:id", optionalAuth, h.GetByID)
	projects.GET("/:id/members", optionalAuth, h.ListMembers)
	public.GET("/collaborations", h.List)

	protected.POST("/projects", h.Create)
	protected.POST("/collaborations/from-discussion", h.CreateFromDiscussion)
	protected.POST("/collaborations/invite", h.InviteFromDiscussion)
	protected.POST("/projects/:id/members", h.AddProjectMembers)
	protected.POST("/collaborations/:id/members", h.AddProjectMembers)
	protected.PATCH("/projects/:id", h.Update)
	protected.DELETE("/projects/:id", h.Delete)
	protected.POST("/projects/:id/applications", h.Apply)
	protected.GET("/projects/:id/applications", h.ListApplications)
	protected.PATCH("/projects/:id/applications/:applicationId", h.UpdateApplicationStatus)
	protected.POST("/projects/:id/milestones", h.CreateMilestone)
	protected.PATCH("/projects/:id/milestones/:milestoneId", h.UpdateMilestone)
	protected.POST("/collaborations/requests", h.SubmitCollabRequest)
	// Reuse the same wildcard name as the existing discussion routes. Gin does
	// not allow different parameter names on the same wildcard path segment.
	protected.POST("/discussions/:id/collaboration-requests", h.SubmitDiscussionCollabRequest)
	protected.GET("/collaborations/requests", h.ListCollabRequests)
	protected.PATCH("/collaborations/requests/:id/approve", h.ApproveCollabRequest)
	protected.PATCH("/collaborations/requests/:id/reject", h.RejectCollabRequest)
	protected.POST("/collaboration-requests/:id/approve", h.ApproveCollabRequest)
	protected.POST("/collaboration-requests/:id/reject", h.RejectCollabRequest)
	protected.DELETE("/collaborations/requests/:id", h.WithdrawCollabRequest)
}
