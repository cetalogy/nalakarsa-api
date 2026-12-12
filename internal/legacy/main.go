package main

import (
	"flag"
	"log"
	identitydb "nalakarsa/identity/database"
	"net/http"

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
	connectionservice "nalakarsa/community/service/connection"
	conversationservice "nalakarsa/community/service/conversation"
	dashboardservice "nalakarsa/community/service/dashboard"
	discussionservice "nalakarsa/community/service/discussion"
	notificationservice "nalakarsa/community/service/notification"
	projectservice "nalakarsa/community/service/project"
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
	"nalakarsa/internal/config"
	"nalakarsa/internal/legacy/database"
	"nalakarsa/internal/middleware"
	"nalakarsa/internal/utils"
	homepagehandler "nalakarsa/timeline/handler/homepage"
	publicationhandler "nalakarsa/timeline/handler/publication"
	homerepository "nalakarsa/timeline/repository/homepage"
	publicationrepository "nalakarsa/timeline/repository/publication"
	homepageService "nalakarsa/timeline/service/homepage"
	publicationservice "nalakarsa/timeline/service/publication"

	connectionroutes "nalakarsa/community/routes/connection"
	conversationroutes "nalakarsa/community/routes/conversation"
	dashboardroutes "nalakarsa/community/routes/dashboard"
	discussionroutes "nalakarsa/community/routes/discussion"
	notificationroutes "nalakarsa/community/routes/notification"
	projectroutes "nalakarsa/community/routes/project"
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
	"nalakarsa/internal/legacy/seed"
	"nalakarsa/internal/routes"
	homeroutes "nalakarsa/timeline/routes/homepage"
	publicationroutes "nalakarsa/timeline/routes/publication"

	"github.com/gin-gonic/gin"
)

func main() {
	seedFlag := flag.Bool("seed", false, "run database seeder and exit")
	seedDiscussionFlag := flag.Bool("seed-discussions", false, "append discussion demo data without deleting existing data")
	flag.Parse()

	log.Println("Starting Nalakarsa Backend API Server...")
	cfg := config.LoadConfig()
	if err := config.ConfigureJWT(cfg, ""); err != nil {
		log.Fatalf("Invalid JWT configuration: %v", err)
	}
	db, err := database.InitDB(cfg)
	if err != nil {
		log.Fatalf("Critical Error: Database initialization failed: %v", err)
	}
	if err := identitydb.SeedExpertise(db); err != nil {
		log.Fatalf("Critical Error: Expertise seed failed: %v", err)
	}
	if cfg.DBAutoMigrate {
		if err := identitydb.SeedSkills(db); err != nil {
			log.Fatalf("Critical Error: Skill seed failed: %v", err)
		}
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
	identitydb.StartRefreshTokenCleanup(db)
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
	projectroutes.RegisterRoutes(v1, protected, projHandler, cfg)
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
