package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"nalakarsa/identity/database"
	assethandler "nalakarsa/identity/handler/asset"
	authhandler "nalakarsa/identity/handler/auth"
	expertisehandler "nalakarsa/identity/handler/expertise"
	industryhandler "nalakarsa/identity/handler/industry"
	institutionhandler "nalakarsa/identity/handler/institution"
	knowledgehandler "nalakarsa/identity/handler/knowledge"
	locationhandler "nalakarsa/identity/handler/location"
	organizationhandler "nalakarsa/identity/handler/organization"
	skillhandler "nalakarsa/identity/handler/skill"
	topichandler "nalakarsa/identity/handler/topic"
	userhandler "nalakarsa/identity/handler/user"
	expertiserepository "nalakarsa/identity/repository/expertise"
	industryrepository "nalakarsa/identity/repository/industry"
	institutionrepository "nalakarsa/identity/repository/institution"
	knowledgerepository "nalakarsa/identity/repository/knowledge"
	locationrepository "nalakarsa/identity/repository/location"
	organizationrepository "nalakarsa/identity/repository/organization"
	skillrepository "nalakarsa/identity/repository/skill"
	topicrepository "nalakarsa/identity/repository/topic"
	userrepository "nalakarsa/identity/repository/user"
	assetroutes "nalakarsa/identity/routes/asset"
	authroutes "nalakarsa/identity/routes/auth"
	expertiseroutes "nalakarsa/identity/routes/expertise"
	industryroutes "nalakarsa/identity/routes/industry"
	institutionroutes "nalakarsa/identity/routes/institution"
	knowledgeroutes "nalakarsa/identity/routes/knowledge"
	locationroutes "nalakarsa/identity/routes/location"
	organizationroutes "nalakarsa/identity/routes/organization"
	skillroutes "nalakarsa/identity/routes/skill"
	topicroutes "nalakarsa/identity/routes/topic"
	userroutes "nalakarsa/identity/routes/user"
	authservice "nalakarsa/identity/service/auth"
	expertiseservice "nalakarsa/identity/service/expertise"
	industryservice "nalakarsa/identity/service/industry"
	institutionservice "nalakarsa/identity/service/institution"
	knowledgeservice "nalakarsa/identity/service/knowledge"
	locationservice "nalakarsa/identity/service/location"
	organizationservice "nalakarsa/identity/service/organization"
	skillservice "nalakarsa/identity/service/skill"
	topicservice "nalakarsa/identity/service/topic"
	userservice "nalakarsa/identity/service/user"
	"nalakarsa/internal/boot"
	"nalakarsa/internal/config"
	"nalakarsa/internal/dto"
	"nalakarsa/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func Configure(cfg *config.Config, db *gorm.DB, router *gin.Engine) error {
	users := userrepository.NewUserRepository(db)
	stats := communityStatsReader(os.Getenv("COMMUNITY_BASE_URL"), os.Getenv("IDENTITY_TO_COMMUNITY_TOKEN"))
	userService := userservice.NewIdentityUserService(users, cfg, stats)
	user := userhandler.NewUserHandler(userService, cfg)
	auth := authhandler.NewAuthHandler(authservice.NewAuthService(users, cfg))
	assets := assethandler.NewAssetHandler(cfg, users)
	expertise := expertisehandler.NewExpertiseHandler(expertiseservice.NewExpertiseService(expertiserepository.NewExpertiseRepository(db)))
	skill := skillhandler.NewSkillHandler(skillservice.NewSkillService(skillrepository.NewSkillRepository(db)))
	topic := topichandler.NewTopicHandler(topicservice.NewTopicService(topicrepository.NewTopicRepository(db)))
	institution := institutionhandler.NewInstitutionHandler(institutionservice.NewInstitutionService(institutionrepository.NewInstitutionRepository(db)))
	organization := organizationhandler.NewOrganizationHandler(organizationservice.NewOrganizationService(organizationrepository.NewOrganizationRepository(db)))
	location := locationhandler.NewLocationHandler(locationservice.NewLocationService(locationrepository.NewLocationRepository()))
	industry := industryhandler.NewIndustryHandler(industryservice.NewIndustryService(industryrepository.NewIndustryRepository(db)))
	knowledge := knowledgehandler.NewKnowledgeHandler(knowledgeservice.NewKnowledgeService(knowledgerepository.NewKnowledgeRepository(db)))

	v1 := router.Group("/api/v1")
	protected := v1.Group("", middleware.AuthMiddleware(cfg))
	authroutes.RegisterRoutes(v1, protected, auth)
	assetroutes.RegisterRoutes(protected, assets)
	userroutes.RegisterIdentityRoutes(v1, protected, user)
	expertiseroutes.RegisterRoutes(v1, expertise)
	skillroutes.RegisterRoutes(v1, protected, skill)
	topicroutes.RegisterRoutes(v1, protected, topic)
	institutionroutes.RegisterRoutes(v1, institution)
	organizationroutes.RegisterRoutes(v1, organization)
	locationroutes.RegisterRoutes(v1, location)
	industryroutes.RegisterRoutes(v1, industry)
	knowledgeroutes.RegisterRoutes(v1, knowledge)
	router.GET("/internal/v1/profiles/:id", boot.InternalAuth("COMMUNITY_TO_IDENTITY_TOKEN"), publicProfile(db))
	database.StartRefreshTokenCleanup(db)
	return nil
}

func publicProfile(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := uuid.Parse(c.Param("id"))
		if err != nil || id == uuid.Nil {
			c.Status(http.StatusBadRequest)
			return
		}
		var payload []byte
		err = db.WithContext(c.Request.Context()).Raw(`
			SELECT identity_public_profile(users, deleted_at IS NOT NULL)
			FROM users WHERE id = ?`, id).Row().Scan(&payload)
		if errors.Is(err, sql.ErrNoRows) {
			c.Status(http.StatusNotFound)
			return
		}
		if err != nil {
			log.Printf("Identity profile lookup failed: %v", err)
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Data(http.StatusOK, "application/json", payload)
	}
}

func communityStatsReader(baseURL, token string) func(uuid.UUID) (dto.ProfileStats, error) {
	client := &http.Client{
		Timeout: 1500 * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	baseURL = strings.TrimRight(baseURL, "/")
	return func(id uuid.UUID) (dto.ProfileStats, error) {
		var stats dto.ProfileStats
		req, err := http.NewRequest(http.MethodGet, baseURL+"/internal/v1/user-stats/"+id.String(), nil)
		if err != nil {
			return stats, fmt.Errorf("create user stats request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			return stats, fmt.Errorf("request user stats: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return stats, fmt.Errorf("user stats returned HTTP %d", resp.StatusCode)
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&stats); err != nil {
			return stats, fmt.Errorf("decode user stats: %w", err)
		}
		return stats, nil
	}
}
