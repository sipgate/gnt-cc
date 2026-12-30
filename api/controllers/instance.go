package controllers

import (
	"fmt"
	"gnt-cc/middleware"
	"gnt-cc/model"
	"gnt-cc/websocket"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

type InstanceController struct {
	Repository instanceRepository
	Actions    instanceActions
}

// GetAll godoc
// @Summary Get all instances in a given cluster
// @Description ...
// @Produce json
// @Success 200 {object} model.AllInstancesResponse
// @Failure 400 {object} model.ErrorResponse
// @Failure 404 {object} model.ErrorResponse
// @Failure 500 {object} model.ErrorResponse
// @Router /clusters/{cluster}/instances [get]
func (controller *InstanceController) GetAll(c *gin.Context) {
	clusterName := c.Param("cluster")
	instances, err := controller.Repository.GetAll(middleware.RAPIContext(c), clusterName)

	if err != nil {
		abortWithInternalServerError(c, err)
		return
	}

	c.JSON(200, model.AllInstancesResponse{
		Cluster:           clusterName,
		NumberOfInstances: len(instances),
		Instances:         instances,
	})
}

// Start godoc
// @Summary Start an instance in a given cluster
// @Description ...
// @Produce json
// @Success 200 {object} model.JobIDResponse
// @Router /clusters/{cluster}/instances/{instance}/start [post]
func (controller *InstanceController) Start(c *gin.Context) {
	controller.simpleAction(c, "startup", nil)
}

// Restart godoc
// @Summary Restart an instance in a given cluster
// @Description ...
// @Produce json
// @Success 200 {object} model.JobIDResponse
// @Router /clusters/{cluster}/instances/{instance}/restart [post]
func (controller *InstanceController) Restart(c *gin.Context) {
	controller.simpleAction(c, "reboot", nil)
}

// Shutdown godoc
// @Summary Shutdown an instance in a given cluster
// @Description ...
// @Accept json
// @Param body body bodyTimeoutRequest false "optional timeout in seconds; 0 kills the instance immediately"
// @Produce json
// @Success 200 {object} model.JobIDResponse
// @Router /clusters/{cluster}/instances/{instance}/shutdown [post]
func (controller *InstanceController) Shutdown(c *gin.Context) {
	var requestBody bodyTimeoutRequest

	if c.Request.Body != nil {
		if err := c.ShouldBindJSON(&requestBody); err != nil && err.Error() != "EOF" {
			log.WithFields(log.Fields{
				"ip":      c.ClientIP(),
				"request": middleware.RequestIDFrom(c),
				"error":   err,
			}).Warn("malformed JSON body on shutdown request")
			c.AbortWithStatusJSON(400, createErrorBody("request body must be a JSON object of the form {\"timeout\": 120}"))
			return
		}
	}

	if requestBody.Timeout != nil && *requestBody.Timeout < 0 {
		c.AbortWithStatusJSON(400, createErrorBody("timeout must not be negative"))
		return
	}

	controller.simpleAction(c, "shutdown", requestBody.toShutdownBody())
}

// Migrate godoc
// @Summary Migrate an instance in a given cluster
// @Description ...
// @Produce json
// @Success 200 {object} model.JobIDResponse
// @Router /clusters/{cluster}/instances/{instance}/migrate [post]
func (controller *InstanceController) Migrate(c *gin.Context) {
	controller.simpleAction(c, "migrate", nil)
}

// Failover godoc
// @Summary Failover an instance in a given cluster
// @Description ...
// @Produce json
// @Success 200 {object} model.JobIDResponse
// @Router /clusters/{cluster}/instances/{instance}/failover [post]
func (controller *InstanceController) Failover(c *gin.Context) {
	controller.simpleAction(c, "failover", nil)
}

type bodyTimeoutRequest struct {
	Timeout *int `json:"timeout"`
}

// toShutdownBody returns the RAPI request body for a shutdown action:
// nil (RAPI default of 120s) if no timeout was given, otherwise
// {"timeout": seconds}. A timeout of 0 makes Ganeti kill the instance
// process immediately.
func (r bodyTimeoutRequest) toShutdownBody() interface{} {
	if r.Timeout == nil {
		return nil
	}

	return map[string]int{"timeout": *r.Timeout}
}

func (controller *InstanceController) simpleAction(c *gin.Context, action string, body interface{}) {
	clusterName := c.Param("cluster")
	instanceName := c.Param("instance")

	jobID, err := controller.Actions.PerformSimpleInstanceAction(middleware.RAPIContext(c), clusterName, instanceName, action, body)

	if err != nil {
		abortWithInternalServerError(c, err)
		return
	}

	c.JSON(200, model.JobIDResponse{
		JobID: jobID,
	})
}

// Get godoc
// @Summary Get an instance in a given cluster
// @Description ...
// @Produce json
// @Success 200 {object} model.InstanceResponse
// @Failure 400 {object} model.ErrorResponse
// @Failure 404 {object} model.ErrorResponse
// @Failure 500 {object} model.ErrorResponse
// @Router /clusters/{cluster}/instances/{instance} [get]
func (controller *InstanceController) Get(c *gin.Context) {
	clusterName := c.Param("cluster")
	instanceName := c.Param("instance")

	if instanceName == "" {
		c.AbortWithStatusJSON(400, createErrorBody("instance name is required"))
		return
	}

	result, err := controller.Repository.Get(middleware.RAPIContext(c), clusterName, instanceName)

	if err != nil {
		abortWithInternalServerError(c, err)
		return
	}

	if !result.Found {
		c.AbortWithStatusJSON(404, createErrorBody(
			fmt.Sprintf(MsgInstanceNotFound, instanceName, clusterName)))
	}

	c.JSON(200, model.InstanceResponse{
		Cluster:  clusterName,
		Instance: result.Instance,
	})
}

// OpenInstanceConsole godoc
// @Summary Open a websocket connection to a cluster instance console
// @Description ...
// @Failure 400 {object} model.ErrorResponse
// @Failure 404 {object} model.ErrorResponse
// @Failure 500 {object} model.ErrorResponse
// @Router /clusters/{cluster}/instances/{instance}/console [get]
func (controller *InstanceController) OpenInstanceConsole(c *gin.Context) {
	clusterName := c.Param("cluster")
	instanceName := c.Param("instance")

	if instanceName == "" {
		c.AbortWithStatusJSON(400, createErrorBody("instance name is required"))
		return
	}

	result, err := controller.Repository.Get(middleware.RAPIContext(c), clusterName, instanceName)

	if err != nil {
		abortWithInternalServerError(c, err)
		return
	}

	if !result.Found {
		c.AbortWithStatusJSON(404, createErrorBody(
			fmt.Sprintf(MsgInstanceNotFound, instanceName, clusterName)))
	}

	instance := result.Instance

	if !instance.IsRunning {
		c.AbortWithStatusJSON(400, createErrorBody("instance is not running"))
		return
	}

	primaryNode := instance.PrimaryNode
	port := result.NetworkPort

	log.WithFields(log.Fields{
		"user":     jwt.ExtractClaims(c)["id"],
		"cluster":  clusterName,
		"instance": instanceName,
		"node":     primaryNode,
		"port":     port,
		"ip":       c.ClientIP(),
		"request":  middleware.RequestIDFrom(c),
	}).Info("opening instance console")

	err = websocket.PassThrough(c.Writer, c.Request, primaryNode, port, result.ConsoleUsesTLS)

	if err != nil {
		abortWithInternalServerError(c, err)
		return
	}
}
