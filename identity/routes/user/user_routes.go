package userroutes

import (
	userhandler "nalakarsa/identity/handler/user"

	"github.com/gin-gonic/gin"
)

func RegisterRoutes(public *gin.RouterGroup, protected *gin.RouterGroup, h *userhandler.UserHandler, suggestions gin.HandlerFunc) {
	RegisterIdentityRoutes(public, protected, h)
	protected.GET("/users/me/projects", h.GetMyProjects)
	protected.GET("/users/suggestions", suggestions)
}

func RegisterIdentityRoutes(public, protected *gin.RouterGroup, h *userhandler.UserHandler) {
	users := public.Group("/users")
	users.GET("", h.ListUsers)
	users.GET("/search", h.ListUsers)
	users.GET("/:id", h.GetPublicProfile)
	users.GET("/:id/stats", h.GetUserStats)
	users.GET("/:id/followers", h.GetFollowers)
	users.GET("/:id/following", h.GetFollowing)

	protected.GET("/users/me", h.GetProfile)
	protected.GET("/auth/me", h.GetProfile)
	protected.GET("/profile", h.GetProfile)
	protected.PATCH("/users/me", h.UpdateProfile)
	protected.PATCH("/auth/me", h.UpdateProfile)
	protected.PATCH("/profile", h.UpdateProfile)
	protected.GET("/users/me/stats", h.GetMyStats)
	protected.GET("/users/me/followers", h.GetFollowers)
	protected.GET("/users/me/following", h.GetFollowing)
	protected.POST("/users/me/avatar", h.UploadAvatar)
	protected.POST("/users/:id/follow", h.FollowUser)
	protected.DELETE("/users/:id/follow", h.UnfollowUser)
}
