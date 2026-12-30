package main

import (
	"gnt-cc/config"
	"gnt-cc/frontend"
	"gnt-cc/logging"
	"gnt-cc/router"
	"io/fs"
	"net/http"
	"strconv"

	_ "gnt-cc/docs"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

// TODO
// @title GNT-CC
// @version 0.0
// @description An API wrapper with local/ldap authentication around one or more Ganeti RAPI backends

// @contact.name API Support
// @contact.url https://github.com/sipgate/gnt-cc/issues

// @license.name Apache 2.0
// @license.url https://www.apache.org/licenses/LICENSE-2.0.html

// @host localhost:8080
// @BasePath /api/v1

// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name Authorization

func main() {
	config.Init()

	// log lines in the same shape as gin's request log so both
	// interleave readably; level comes from logLevel in the config
	logging.Init()

	if !config.Get().DevelopmentMode {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()
	r := router.New(engine)
	r.SetupAPIRoutes()

	if !config.Get().DevelopmentMode {
		dist := frontend.Dist()
		static, err := fs.Sub(dist, "static")
		if err != nil {
			log.Fatal(err)
		}
		r.InitTemplates(dist)
		engine.StaticFS("/static", http.FS(static))
	}

	bindInfo := config.Get().Bind + ":" + strconv.Itoa(config.Get().Port)
	log.Infof("Starting HTTP server on %s", bindInfo)
	if err := http.ListenAndServe(bindInfo, engine); err != nil {
		log.Fatal(err)
	}
}
