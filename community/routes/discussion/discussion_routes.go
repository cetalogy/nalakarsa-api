package discussionroutes

import (
	"nalakarsa/community/handler/discussion"
	"nalakarsa/internal/config"
	"nalakarsa/internal/middleware"

	"github.com/gin-gonic/gin"
)

func RegisterRoutes(public *gin.RouterGroup, protected *gin.RouterGroup, h *discussionhandler.DiscussionHandler, cfg *config.Config) {
	discussions := public.Group("/discussions")
	discussions.GET("", middleware.OptionalAuthMiddleware(cfg), h.List)
	discussions.GET("/:id", middleware.OptionalAuthMiddleware(cfg), h.GetByID)
	discussions.GET("/:id/replies", middleware.OptionalAuthMiddleware(cfg), h.GetReplies)
	discussions.GET("/:id/collaboration", middleware.OptionalAuthMiddleware(cfg), h.GetByID)

	protected.POST("/discussions", h.Create)
	protected.PATCH("/discussions/:id", h.Update)
	protected.DELETE("/discussions/:id", h.Delete)
	protected.POST("/discussions/:id/collaboration", h.MarkCollaboration)
	protected.POST("/discussions/:id/replies", h.AddReply)
	protected.DELETE("/discussions/:id/replies/:reply_id", h.DeleteReply)
	protected.POST("/discussions/:id/votes", h.Vote)
	protected.DELETE("/discussions/:id/votes", h.Unvote)
	protected.POST("/discussions/:id/upvote", h.Vote)
	protected.DELETE("/discussions/:id/upvote", h.Unvote)
}
