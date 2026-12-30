package controllers

import (
	"encoding/json"
	"fmt"
	"gnt-cc/jobs"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

// SSEJobEvent is one entry of the SSE "job" stream: a job that was added
// to a cluster's queue, changed its status, or was removed (archived).
type SSEJobEvent struct {
	Cluster    string `json:"clusterName"`
	JobID      int    `json:"id"`
	Status     string `json:"status"`
	Summary    string `json:"summary"`
	ReceivedAt int64  `json:"receivedAt"`
	StartedAt  *int64 `json:"startedAt"`
	EndedAt    *int64 `json:"endedAt"`
	Type       string `json:"type"`
}

// EventController serves the SSE live-update stream.
type EventController struct {
	Hub EventHub
}

// EventHub is the subset of jobs.Hub the controller needs.
type EventHub interface {
	Subscribe(clusters []string) chan jobs.Event
	Unsubscribe(ch chan jobs.Event)
}

// Subscribe godoc
// @Summary Live job events for the given clusters (SSE)
// @Description Streams job queue changes (added/updated/removed) as
// @Description server-sent events. The backend polls each cluster's
// @Description RAPI once while at least one client is connected.
// @Produce text/event-stream
// @Param clusters query string true "comma-separated cluster names"
// @Success 200 {object} SSEJobEvent
// @Router /events [get]
func (controller *EventController) Subscribe(c *gin.Context) {
	clusterParam := c.Query("clusters")
	var clusters []string
	if clusterParam != "" {
		for _, name := range strings.Split(clusterParam, ",") {
			name = strings.TrimSpace(name)
			if name != "" {
				clusters = append(clusters, name)
			}
		}
	}

	if len(clusters) == 0 {
		c.AbortWithStatusJSON(400, createErrorBody("query parameter 'clusters' is required"))
		return
	}

	ch := controller.Hub.Subscribe(clusters)
	defer controller.Hub.Unsubscribe(ch)

	log.WithFields(log.Fields{"clusters": clusters}).Debug("SSE client subscribed")

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")

	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()

	clientGone := c.Writer.CloseNotify()
	requestDone := c.Request.Context().Done()

	for {
		select {
		case event, ok := <-ch:
			if !ok {
				return
			}
			if !writeSSE(c.Writer, event) {
				return
			}
		case <-heartbeat.C:
			// comment line as keepalive; also surfaces closed
			// connections on the next write
			if _, err := fmt.Fprint(c.Writer, ": keepalive\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		case <-clientGone:
			return
		case <-requestDone:
			// catches disconnects CloseNotify misses (e.g. an
			// intermediate proxy that keeps the upstream open)
			return
		}
	}
}

func writeSSE(w gin.ResponseWriter, event jobs.Event) bool {
	payload := SSEJobEvent{
		Cluster:    event.Cluster,
		JobID:      event.JobID,
		Status:     "",
		Summary:    "",
		ReceivedAt: 0,
		Type:       eventTypeName(event.Type),
	}
	if event.Job != nil {
		payload.Status = event.Job.Status
		payload.Summary = event.Job.Summary
		payload.ReceivedAt = event.Job.ReceivedAt
		payload.StartedAt = event.Job.StartedAt
		payload.EndedAt = event.Job.EndedAt
	}

	data, err := json.Marshal(payload)
	if err != nil {
		log.WithField("event", event).Warn("could not marshal SSE event")
		return true
	}
	if _, err := fmt.Fprintf(w, "event: job\ndata: %s\n\n", data); err != nil {
		return false
	}
	w.Flush()
	return true
}

func eventTypeName(t jobs.EventType) string {
	switch t {
	case jobs.Added:
		return "added"
	case jobs.Removed:
		return "removed"
	case jobs.Updated:
		return "updated"
	}
	return "unknown"
}
