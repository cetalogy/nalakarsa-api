package main

import (
	"flag"
	"log"
	"net/http"

	"nalakarsa/internal/config"
	"nalakarsa/internal/database"
	assethandler "nalakarsa/internal/handler/asset"
	authhandler "nalakarsa/internal/handler/auth"
	connectionhandler "nalakarsa/internal/handler/connection"
	conversationhandler "nalakarsa/internal/handler/conversation"
	dashboardhandler "nalakarsa/internal/handler/dashboard"
	discussionhandler "nalakarsa/internal/handler/discussion"
	expertisehandler "nalakarsa/internal/handler/expertise"
	homepagehandler "nalakarsa/internal/handler/homepage"
	industryhandler "nalakarsa/internal/handler/industry"
	institutionhandler "nalakarsa/internal/handler/institution"
	knowledgehandler "nalakarsa/internal/handler/knowledge"
	locationhandler "nalakarsa/internal/handler/location"
	notificationhandler "nalakarsa/internal/handler/notification"
	organizationhandler "nalakarsa/internal/handler/organization"
	projecthandler "nalakarsa/internal/handler/project"
	publicationhandler "nalakarsa/internal/handler/publication"
	skillhandler "nalakarsa/internal/handler/skill"
	topichandler "nalakarsa/internal/handler/topic"
	userhandler "nalakarsa/internal/handler/user"
	"nalakarsa/internal/middleware"
	connectionrepository "nalakarsa/internal/repository/connection"
	conversationrepository "nalakarsa/internal/repository/conversation"
	discussionrepository "nalakarsa/internal/repository/discussion"
	expertiserepository "nalakarsa/internal/repository/expertise"
	homerepository "nalakarsa/internal/repository/homepage"
	industryrepository "nalakarsa/internal/repository/industry"
	institutionrepository "nalakarsa/internal/repository/institution"
	knowledgerepository "nalakarsa/internal/repository/knowledge"
	locationrepository "nalakarsa/internal/repository/location"
	notificationrepository "nalakarsa/internal/repository/notification"
	organizationrepository "nalakarsa/internal/repository/organization"
	projectrepository "nalakarsa/internal/repository/project"
	publicationrepository "nalakarsa/internal/repository/publication"
	skillrepository "nalakarsa/internal/repository/skill"
	topicrepository "nalakarsa/internal/repository/topic"
	userrepository "nalakarsa/internal/repository/user"
	authservice "nalakarsa/internal/service/auth"
	connectionservice "nalakarsa/internal/service/connection"
	conversationservice "nalakarsa/internal/service/conversation"
	dashboardservice "nalakarsa/internal/service/dashboard"
	discussionservice "nalakarsa/internal/service/discussion"
	expertiseservice "nalakarsa/internal/service/expertise"
	homepageService "nalakarsa/internal/service/homepage"
	industryservice "nalakarsa/internal/service/industry"
	institutionservice "nalakarsa/internal/service/institution"
	knowledgeservice "nalakarsa/internal/service/knowledge"
	locationservice "nalakarsa/internal/service/location"
	notificationservice "nalakarsa/internal/service/notification"
	organizationservice "nalakarsa/internal/service/organization"
	projectservice "nalakarsa/internal/service/project"
	publicationservice "nalakarsa/internal/service/publication"
	skillservice "nalakarsa/internal/service/skill"
	topicservice "nalakarsa/internal/service/topic"
	userservice "nalakarsa/internal/service/user"
	"nalakarsa/internal/utils"

	"nalakarsa/internal/routes"
	assetroutes "nalakarsa/internal/routes/asset"
	authroutes "nalakarsa/internal/routes/auth"
	connectionroutes "nalakarsa/internal/routes/connection"
	conversationroutes "nalakarsa/internal/routes/conversation"
	dashboardroutes "nalakarsa/internal/routes/dashboard"
	discussionroutes "nalakarsa/internal/routes/discussion"
	expertiseroutes "nalakarsa/internal/routes/expertise"
	homeroutes "nalakarsa/internal/routes/homepage"
	industryroutes "nalakarsa/internal/routes/industry"
	institutionroutes "nalakarsa/internal/routes/institution"
	knowledgeroutes "nalakarsa/internal/routes/knowledge"
	locationroutes "nalakarsa/internal/routes/location"
	notificationroutes "nalakarsa/internal/routes/notification"
	organizationroutes "nalakarsa/internal/routes/organization"
	projectroutes "nalakarsa/internal/routes/project"
	publicationroutes "nalakarsa/internal/routes/publication"
	skillroutes "nalakarsa/internal/routes/skill"
	topicroutes "nalakarsa/internal/routes/topic"
	userroutes "nalakarsa/internal/routes/user"
	"nalakarsa/seed"

	"github.com/gin-gonic/gin"
)

func main() {
	bootstrap := flag.Bool("bootstrap", false, "initialize an empty database and exit")
	seedFlag := flag.Bool("seed", false, "run database seeder and exit")
	seedDiscussionFlag := flag.Bool("seed-discussions", false, "append discussion demo data without deleting existing data")
	flag.Parse()

	log.Println("Starting Nalakarsa Backend API Server...")
	cfg := config.LoadConfig()
	if *bootstrap {
		cfg.DBAutoMigrate = true
		cfg.RequireEmptyDB = true
	}
	db, err := database.InitDB(cfg)
	if err != nil {
		log.Fatalf("Critical Error: Database initialization failed: %v", err)
	}
	if cfg.DBAutoMigrate {
		if err := seed.SeedExpertise(db); err != nil {
			log.Fatalf("Critical Error: Expertise seed failed: %v", err)
		}
		if err := seed.SeedSkills(db); err != nil {
			log.Fatalf("Critical Error: Skill seed failed: %v", err)
		}
	}
	if *bootstrap {
		return
	}
	if *seedFlag {
		if err := seed.SeedData(db); err != nil {
			log.Fatalf("Critical Error: Seeding database failed: %v", err)
		}
		log.Println("Database seeding completed. Exiting application...")
		return
	}
	if *seedDiscussionFlag {
		if err := seed.SeedDiscussionData(db); err != nil {
			log.Fatalf("Critical Error: Discussion seed failed: %v", err)
		}
		log.Println("Discussion data seeding completed. Existing data was preserved. Exiting application...")
		return
	}
	database.StartRefreshTokenCleanup(db)
	userRepo := userrepository.NewUserRepository(db)
	discRepo := discussionrepository.NewDiscussionRepository(db)
	expertiseRepo := expertiserepository.NewExpertiseRepository(db)
	skillRepo := skillrepository.NewSkillRepository(db)
	connRepo := connectionrepository.NewConnectionRepository(db)
	projRepo := projectrepository.NewProjectRepository(db)
	publicationRepo := publicationrepository.NewPublicationRepository(db)
	topicRepo := topicrepository.NewTopicRepository(db)
	convRepo := conversationrepository.NewConversationRepository(db)
	notifRepo := notificationrepository.NewNotificationRepository(db)
	homeRepo := homerepository.NewHomepageRepository(db)
	institutionRepo := institutionrepository.NewInstitutionRepository(db)
	organizationRepo := organizationrepository.NewOrganizationRepository(db)
	locationRepo := locationrepository.NewLocationRepository()
	industryRepo := industryrepository.NewIndustryRepository(db)
	knowledgeRepo := knowledgerepository.NewKnowledgeRepository(db)
	authService := authservice.NewAuthService(userRepo, cfg)
	userService := userservice.NewUserService(userRepo, connRepo, projRepo, notifRepo, cfg)
	discService := discussionservice.NewDiscussionService(discRepo, userRepo, cfg)
	expertiseService := expertiseservice.NewExpertiseService(expertiseRepo)
	skillService := skillservice.NewSkillService(skillRepo)
	connService := connectionservice.NewConnectionService(connRepo, userRepo)
	projService := projectservice.NewProjectService(projRepo, userRepo, discRepo, notifRepo)
	publicationService := publicationservice.NewPublicationService(publicationRepo)
	topicService := topicservice.NewTopicService(topicRepo)
	convService := conversationservice.NewConversationService(convRepo, userRepo, notifRepo, cfg)
	notifService := notificationservice.NewNotificationService(notifRepo)
	dashService := dashboardservice.NewDashboardService(projRepo, connRepo, convRepo, notifRepo)
	homeService := homepageService.NewHomepageService(homeRepo)
	institutionService := institutionservice.NewInstitutionService(institutionRepo)
	organizationService := organizationservice.NewOrganizationService(organizationRepo)
	locationService := locationservice.NewLocationService(locationRepo)
	industryService := industryservice.NewIndustryService(industryRepo)
	knowledgeService := knowledgeservice.NewKnowledgeService(knowledgeRepo)
	authHandler := authhandler.NewAuthHandler(authService)
	assetHandler := assethandler.NewAssetHandler(cfg, userRepo)
	userHandler := userhandler.NewUserHandler(userService, cfg)
	discHandler := discussionhandler.NewDiscussionHandler(discService)
	expertiseHandler := expertisehandler.NewExpertiseHandler(expertiseService)
	skillHandler := skillhandler.NewSkillHandler(skillService)
	connHandler := connectionhandler.NewConnectionHandler(connService)
	projHandler := projecthandler.NewProjectHandler(projService)
	publicationHandler := publicationhandler.NewPublicationHandler(publicationService)
	topicHandler := topichandler.NewTopicHandler(topicService)
	convHandler := conversationhandler.NewConversationHandler(convService)
	notifHandler := notificationhandler.NewNotificationHandler(notifService)
	dashHandler := dashboardhandler.NewDashboardHandler(dashService)
	homeHandler := homepagehandler.NewHomepageHandler(homeService)
	institutionHandler := institutionhandler.NewInstitutionHandler(institutionService)
	organizationHandler := organizationhandler.NewOrganizationHandler(organizationService)
	locationHandler := locationhandler.NewLocationHandler(locationService)
	industryHandler := industryhandler.NewIndustryHandler(industryService)
	knowledgeHandler := knowledgehandler.NewKnowledgeHandler(knowledgeService)
	r := routes.NewRouter(cfg)
	r.GET("/healthz", func(c *gin.Context) {
		var ready int
		if err := db.WithContext(c.Request.Context()).Raw("SELECT 1 FROM users, discussions LIMIT 0").Scan(&ready).Error; err != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	v1 := r.Group("/api/v1")
	protected := v1.Group("")
	protected.Use(middleware.AuthMiddleware(cfg))

	authroutes.RegisterRoutes(v1, protected, authHandler)
	assetroutes.RegisterRoutes(protected, assetHandler)
	userroutes.RegisterRoutes(v1, protected, userHandler, connHandler.GetSuggestions)
	discussionroutes.RegisterRoutes(v1, protected, discHandler, cfg)
	expertiseroutes.RegisterRoutes(v1, expertiseHandler)
	skillroutes.RegisterRoutes(v1, protected, skillHandler)
	connectionroutes.RegisterRoutes(protected, connHandler)
	projectroutes.RegisterRoutes(v1, protected, projHandler)
	publicationroutes.RegisterRoutes(protected, publicationHandler)
	topicroutes.RegisterRoutes(v1, protected, topicHandler)
	institutionroutes.RegisterRoutes(v1, institutionHandler)
	organizationroutes.RegisterRoutes(v1, organizationHandler)
	locationroutes.RegisterRoutes(v1, locationHandler)
	industryroutes.RegisterRoutes(v1, industryHandler)
	knowledgeroutes.RegisterRoutes(v1, knowledgeHandler)
	conversationroutes.RegisterRoutes(protected, convHandler)
	notificationroutes.RegisterRoutes(protected, notifHandler)
	dashboardroutes.RegisterRoutes(protected, dashHandler)
	homeroutes.RegisterRoutes(v1, homeHandler)
	r.GET("/", func(c *gin.Context) {
		utils.JSONResponse(c, http.StatusOK, "Nalakarsa Backend API Server", gin.H{
			"status":  "healthy",
			"service": "Nalakarsa Backend API Server",
			"version": "1.0.0",
		}, nil)
	})
	log.Printf("Server successfully started on port %s in %s mode\n", cfg.Port, cfg.Env)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("Critical Error: Server failed to start: %v", err)
	}
}
