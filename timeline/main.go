package main

import (
	"errors"
	"os"

	"nalakarsa/internal/boot"
	"nalakarsa/internal/config"
	"nalakarsa/internal/middleware"
	"nalakarsa/internal/servicebus"
	"nalakarsa/timeline/database"
	"nalakarsa/timeline/handler/feed"
	homepagehandler "nalakarsa/timeline/handler/homepage"
	publicationhandler "nalakarsa/timeline/handler/publication"
	homepagerepository "nalakarsa/timeline/repository/homepage"
	publicationrepository "nalakarsa/timeline/repository/publication"
	homepageroutes "nalakarsa/timeline/routes/homepage"
	publicationroutes "nalakarsa/timeline/routes/publication"
	homepageservice "nalakarsa/timeline/service/homepage"
	publicationservice "nalakarsa/timeline/service/publication"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func main() {
	boot.Run("timeline", configure, database.Migrate)
}

func configure(cfg *config.Config, db *gorm.DB, router *gin.Engine) error {
	if os.Getenv("IDENTITY_TO_TIMELINE_TOKEN") == "" {
		return errors.New("IDENTITY_TO_TIMELINE_TOKEN is required")
	}

	v1 := router.Group("/api/v1")
	protected := v1.Group("", middleware.AuthMiddleware(cfg))

	homeService := homepageservice.NewHomepageService(homepagerepository.NewHomepageRepository(db))
	homepageroutes.RegisterRoutes(v1, homepagehandler.NewHomepageHandler(homeService))

	publicationService := publicationservice.NewPublicationService(publicationrepository.NewPublicationRepository(db))
	publicationroutes.RegisterRoutes(protected, publicationhandler.NewPublicationHandler(publicationService))
	feed.RegisterFeed(protected, db, os.Getenv("COMMUNITY_BASE_URL"), os.Getenv("TIMELINE_TO_COMMUNITY_TOKEN"))

	auth := boot.EventAuth(map[string]string{
		"profile":    "IDENTITY_TO_TIMELINE_TOKEN",
		"follow":     "IDENTITY_TO_TIMELINE_TOKEN",
		"discussion": "COMMUNITY_TO_TIMELINE_TOKEN",
		"project":    "COMMUNITY_TO_TIMELINE_TOKEN",
	})
	servicebus.Register(router, db, auth, database.ApplyEvent)
	return nil
}
