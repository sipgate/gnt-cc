// Package mcp exposes gnt-cc's read-only Ganeti cluster data to AI agents
// via the Model Context Protocol (streamable HTTP transport).
//
// The tool surface is strictly read-only: it is built exclusively from the
// repository layer, and the write actions (instance start/restart/shutdown/
// migrate/failover) are not wired up at all. It is mounted at /mcp by the
// router when mcp.enabled is true, guarded by static API-key authentication.
package mcp

import (
	"gnt-cc/repository"
	"gnt-cc/services"
)

// Dependencies bundles the repositories the MCP tools read from. They are
// the same instances the REST API uses.
type Dependencies struct {
	ClusterRepository  *repository.ClusterRepository
	InstanceRepository *repository.InstanceRepository
	NodeRepository     *repository.NodeRepository
	JobRepository      *repository.JobRepository
	SearchService      *services.SearchService
}
