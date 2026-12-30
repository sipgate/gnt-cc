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
	log.WithFields(startupSummary()).Info("starting gnt-cc")
	if err := http.ListenAndServe(bindInfo, engine); err != nil {
		log.Fatal(err)
	}
}

// startupSummary collects the non-secret parts of the effective config,
// so the log shows what this instance actually runs with. Credentials
// never appear in it.
func startupSummary() log.Fields {
	c := config.Get()
	clusterNames := make([]string, 0, len(c.Clusters))
	for _, cluster := range c.Clusters {
		clusterNames = append(clusterNames, cluster.Name)
	}
	return log.Fields{
		"bind":            c.Bind + ":" + strconv.Itoa(c.Port),
		"authMethod":      c.AuthenticationMethod,
		"clusters":        clusterNames,
		"developmentMode": c.DevelopmentMode,
		"ldapHost":        c.LDAPConfig.Host,
		"mcp":             c.MCP.Enabled,
		"publicUrl":       c.PublicUrl,
		"rapiTLSVerify":   !c.RapiConfig.SkipCertificateVerify,
	}
}
