package main

import (
	"net/http"
	"os"
	"time"

	connectionhandler "nalakarsa/community/handler/connection"
	conversationhandler "nalakarsa/community/handler/conversation"
	dashboardhandler "nalakarsa/community/handler/dashboard"
	discussionhandler "nalakarsa/community/handler/discussion"
	notificationhandler "nalakarsa/community/handler/notification"
	projecthandler "nalakarsa/community/handler/project"
	connectionrepository "nalakarsa/community/repository/connection"
	conversationrepository "nalakarsa/community/repository/conversation"
	discussionrepository "nalakarsa/community/repository/discussion"
	notificationrepository "nalakarsa/community/repository/notification"
	projectrepository "nalakarsa/community/repository/project"
	connectionroutes "nalakarsa/community/routes/connection"
	conversationroutes "nalakarsa/community/routes/conversation"
	dashboardroutes "nalakarsa/community/routes/dashboard"
	discussionroutes "nalakarsa/community/routes/discussion"
	notificationroutes "nalakarsa/community/routes/notification"
	projectroutes "nalakarsa/community/routes/project"
	connectionservice "nalakarsa/community/service/connection"
	conversationservice "nalakarsa/community/service/conversation"
	dashboardservice "nalakarsa/community/service/dashboard"
	discussionservice "nalakarsa/community/service/discussion"
	notificationservice "nalakarsa/community/service/notification"
	projectservice "nalakarsa/community/service/project"
	userrepository "nalakarsa/identity/repository/user"
	"nalakarsa/internal/boot"
	"nalakarsa/internal/config"
	"nalakarsa/internal/middleware"
	"nalakarsa/internal/servicebus"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func Configure(cfg *config.Config, db *gorm.DB, router *gin.Engine) error {
	profiles := &profileReader{
		db: db, local: userrepository.NewUserRepository(db),
		url: os.Getenv("IDENTITY_BASE_URL"), token: os.Getenv("COMMUNITY_TO_IDENTITY_TOKEN"),
		client: &http.Client{Timeout: 1100 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
	discussions := discussionrepository.NewDiscussionRepository(db)
	projects := projectrepository.NewProjectRepository(db)
	connections := connectionrepository.NewConnectionRepository(db)
	conversations := conversationrepository.NewConversationRepository(db)
	notifications := notificationrepository.NewNotificationRepository(db)

	v1 := router.Group("/api/v1")
	protected := v1.Group("", middleware.AuthMiddleware(cfg), profiles.hydrateActor)
	dh := discussionhandler.NewDiscussionHandler(discussionservice.NewDiscussionService(discussions, profiles, cfg))
	ph := projecthandler.NewProjectHandler(projectservice.NewProjectService(projects, profiles, discussions, notifications))
	ch := connectionhandler.NewConnectionHandler(connectionservice.NewConnectionService(connections, profiles))
	conversation := conversationhandler.NewConversationHandler(conversationservice.NewConversationService(conversations, profiles, notifications, cfg))
	notificationsHandler := notificationhandler.NewNotificationHandler(notificationservice.NewNotificationService(notifications))
	dashboard := dashboardhandler.NewDashboardHandler(dashboardservice.NewDashboardService(projects, connections, conversations, notifications))

	discussionroutes.RegisterRoutes(v1, protected, dh, cfg)
	projectroutes.RegisterRoutes(v1, protected, ph, cfg)
	connectionroutes.RegisterRoutes(protected, ch)
	conversationroutes.RegisterRoutes(protected, conversation)
	dashboardroutes.RegisterRoutes(protected, dashboard)
	notificationroutes.RegisterRoutes(protected, notificationsHandler)
	protected.GET("/users/suggestions", ch.GetSuggestions)
	protected.GET("/users/me/projects", ph.GetMyProjects)

	router.GET("/internal/v1/user-stats/:id", boot.InternalAuth("IDENTITY_TO_COMMUNITY_TOKEN"), userStats(db))
	router.POST("/internal/v1/feed/visible", boot.InternalAuth("TIMELINE_TO_COMMUNITY_TOKEN"), visibleFeed(db))
	servicebus.Register(router, db, boot.EventAuth(map[string]string{
		"profile": "IDENTITY_TO_COMMUNITY_TOKEN",
		"follow":  "IDENTITY_TO_COMMUNITY_TOKEN",
	}), consumeEvent)
	return nil
}
