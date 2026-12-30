package router

import (
	"crypto/tls"
	"gnt-cc/actions"
	"gnt-cc/auth"
	"gnt-cc/config"
	"gnt-cc/controllers"
	"gnt-cc/jobs"
	"gnt-cc/mcp"
	"gnt-cc/middleware"
	"gnt-cc/query"
	"gnt-cc/rapi_client"
	"gnt-cc/repository"
	"gnt-cc/services"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

type router struct {
	engine               *gin.Engine
	clusterController    controllers.ClusterController
	instanceController   controllers.InstanceController
	statisticsController controllers.StatisticsController
	nodeController       controllers.NodeController
	jobController        controllers.JobController
	searchController     controllers.SearchController
	healthController     controllers.HealthController
	eventController      controllers.EventController

	clusterRepository  *repository.ClusterRepository
	instanceRepository *repository.InstanceRepository
	nodeRepository     *repository.NodeRepository
	jobRepository      *repository.JobRepository
	searchService      *services.SearchService
}

func New(engine *gin.Engine) *router {
	engine.Use(middleware.RequestID())
	engine.Use(middleware.AccessLog())
	engine.Use(gin.Recovery())

	corsConfig := cors.DefaultConfig()
	corsConfig.AllowOrigins = []string{config.Get().PublicUrl}
	corsConfig.AllowMethods = []string{"GET", "POST"}
	corsConfig.AllowHeaders = []string{"Origin", "Content-Length", "Content-Type", "Authorization"}
	engine.Use(cors.New(corsConfig))

	rapiClient, err := createRAPIClientFromConfig(config.Get().Clusters, config.Get().RapiConfig)
	if err != nil {
		panic(err)
	}

	clusterRepository := repository.ClusterRepository{}
	instanceRepository := repository.InstanceRepository{RAPIClient: rapiClient, QueryPerformer: &query.Performer{}}
	instanceActions := actions.InstanceActions{RAPIClient: rapiClient}
	groupRepository := repository.GroupRepository{RAPIClient: rapiClient}
	nodeRepository := repository.NodeRepository{RAPIClient: rapiClient, GroupRepository: groupRepository}
	jobRepository := repository.JobRepository{RAPIClient: rapiClient}
	eventHub := jobs.NewHub(jobs.NewRAPIAdapter(rapiClient), 2*time.Second)
	resourcesService := services.ResourcesService{ClusterRepository: &clusterRepository, InstanceRepository: &instanceRepository, NodeRepository: &nodeRepository}
	searchService := services.SearchService{ResourcesService: &resourcesService}

	r := router{
		engine:             engine,
		clusterRepository:  &clusterRepository,
		instanceRepository: &instanceRepository,
		nodeRepository:     &nodeRepository,
		jobRepository:      &jobRepository,
		searchService:      &searchService,
	}

	r.clusterController = controllers.ClusterController{}
	r.instanceController = controllers.InstanceController{
		Repository: &instanceRepository,
		Actions:    &instanceActions,
	}
	r.nodeController = controllers.NodeController{
		Repository:         &nodeRepository,
		InstanceRepository: &instanceRepository,
	}
	r.statisticsController = controllers.StatisticsController{
		InstanceRepository: &instanceRepository,
		NodeRepository:     &nodeRepository,
	}
	r.jobController = controllers.JobController{
		Repository: &jobRepository,
	}
	r.searchController = controllers.SearchController{
		SearchService: &searchService,
	}
	r.healthController = controllers.HealthController{}
	r.eventController = controllers.EventController{Hub: eventHub}

	return &r
}

func createRAPIClientFromConfig(configs []config.ClusterConfig, rapiConfig config.RapiConfig) (rapi_client.Client, error) {
	return rapi_client.New(configs, createHTTPTransport(rapiConfig.SkipCertificateVerify))
}

func createHTTPTransport(skipCertificateVerify bool) *http.Transport {
	return &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: skipCertificateVerify},
		Dial: (&net.Dialer{
			Timeout: 5 * time.Second,
		}).Dial,
		TLSHandshakeTimeout: 5 * time.Second,
	}
}

func (r *router) InitTemplates(dist fs.FS) {
	var err error
	var message *template.Template

	tmpl, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		panic(err)
	}

	if message, err = template.New("index.html").Parse(string(tmpl)); err != nil {
		panic(err)
	}

	r.engine.SetHTMLTemplate(message)
}

func (r *router) SetupAPIRoutes() {
	authMiddleware := auth.GetMiddleware()

	r.engine.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	if config.Get().MCP.Enabled {
		mcpHandler := mcp.NewHandler(mcp.Dependencies{
			ClusterRepository:  r.clusterRepository,
			InstanceRepository: r.instanceRepository,
			NodeRepository:     r.nodeRepository,
			JobRepository:      r.jobRepository,
			SearchService:     r.searchService,
		})
		// The key check is a per-route handler: gin attaches the chain at
		// registration time, so a global Use() here would not apply to these
		// routes.
		requireKey := func(c *gin.Context) {
			if !auth.CheckAPIKey(c.Request, config.Get().MCP.ApiKey) {
				log.WithFields(log.Fields{
					"ip":      c.ClientIP(),
					"request": middleware.RequestIDFrom(c),
				}).Warn("MCP request rejected: invalid or missing API key")
				c.Header("WWW-Authenticate", `Bearer realm="gnt-cc"`)
				c.AbortWithStatus(401)
				return
			}
			c.Next()
		}
		wrapped := gin.WrapH(mcpHandler)
		r.engine.GET("/mcp", requireKey, wrapped)
		r.engine.POST("/mcp", requireKey, wrapped)
		r.engine.DELETE("/mcp", requireKey, wrapped)
		log.Info("MCP server enabled at /mcp (read-only, API key required)")
	}

	v1 := r.engine.Group("/api/v1")
	{
		v1.GET("/health", r.healthController.GetHealth)
		v1.POST("/login", authMiddleware.LoginHandler)
		v1.POST("/logout", func(c *gin.Context) {
			// logout runs unauthenticated (it must work with an
			// expired cookie too), so the user comes from the raw
			// cookie, best-effort
			username := ""
			if token, err := c.Cookie("jwt"); err == nil && token != "" {
				if parsed, err := authMiddleware.ParseTokenString(token); err == nil {
					if id, ok := jwt.ExtractClaimsFromToken(parsed)[authMiddleware.IdentityKey].(string); ok {
						username = id
					}
				}
			}
			authMiddleware.LogoutHandler(c)
			log.WithFields(log.Fields{
				"user":    username,
				"ip":      c.ClientIP(),
				"request": middleware.RequestIDFrom(c),
			}).Info("logout")
		})
	}

	authenticated := v1.Group("")
	authenticated.Use(authMiddleware.MiddlewareFunc())
	{
		authenticated.GET("/user", func(c *gin.Context) {
			user, _ := c.Get(authMiddleware.IdentityKey)

			c.JSON(200, gin.H{
				"username": user.(*auth.User).Username,
			})
		})

		authenticated.GET("/clusters", r.clusterController.GetAll)
		authenticated.GET("/events", r.eventController.Subscribe)
	}

	authenticated.GET("/search", r.searchController.Search)

	withCluster := authenticated.Group("/clusters/:cluster")
	withCluster.Use(middleware.RequireCluster())
	{
		withCluster.GET("/nodes", r.nodeController.GetAll)
		withCluster.GET("/nodes/:node", r.nodeController.Get)
		withCluster.GET("/instances", r.instanceController.GetAll)
		withCluster.GET("/instances/:instance", r.instanceController.Get)
		withCluster.GET("/instances/:instance/console", r.instanceController.OpenInstanceConsole)
		withCluster.POST("/instances/:instance/start", r.instanceController.Start)
		withCluster.POST("/instances/:instance/restart", r.instanceController.Restart)
		withCluster.POST("/instances/:instance/shutdown", r.instanceController.Shutdown)
		withCluster.POST("/instances/:instance/migrate", r.instanceController.Migrate)
		withCluster.POST("/instances/:instance/failover", r.instanceController.Failover)
		withCluster.GET("/statistics", r.statisticsController.Get)
		withCluster.GET("/jobs", r.jobController.GetAll)
		withCluster.GET("/jobs/many", r.jobController.GetManyWithLogs)
		withCluster.GET("/jobs/:job", r.jobController.Get)
	}

	r.engine.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path

		if strings.HasPrefix(path, "/api") {
			c.JSON(404, gin.H{"code": "PAGE_NOT_FOUND", "message": "Page not found"})
			return
		}

		c.HTML(http.StatusOK, "index.html", gin.H{})
	})
}
