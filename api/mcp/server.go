package mcp

import (
	"context"
	"net/http"

	log "github.com/sirupsen/logrus"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const serverInstructions = `gnt-cc gives you READ-ONLY access to one or more Ganeti clusters through the gnt-cc gateway.

What you can do:
- Discover the configured clusters (list_clusters, get_cluster).
- Inspect nodes: list all nodes or get one with its primary/secondary instances (list_nodes, get_node).
- Inspect instances (VMs): list all or get full details of one — CPU, memory, disks, NICs, hypervisor and boot settings, running state (list_instances, get_instance).
- Inspect jobs: list recent jobs or get one with its log (list_jobs, get_job).
- Find resources by name across clusters (search).

How to use it:
- Call list_clusters first to learn the cluster names; every other tool takes a "cluster" argument that must match one of them.
- Use list_* tools for overviews and get_* tools for details on a specific resource.
- Memory and disk sizes are reported in MiB; job timestamps are Unix seconds.
- If a resource is not found, the tool returns found=false.

This server is read-only: it cannot start, stop, restart, migrate, fail over, create or delete anything. Do not attempt destructive operations through it.`

// NewServer builds the MCP server with all read-only tools registered.
func NewServer(deps Dependencies) *mcp.Server {
	server := mcp.NewServer(
		&mcp.Implementation{Name: "gnt-cc", Version: version},
		&mcp.ServerOptions{
			Instructions: serverInstructions,
			// The tool set is fixed at startup. Override the SDK's inferred
			// capabilities here, which would advertise tools.listChanged: true.
			// Clients like OMP would then open a subscriptions/listen SSE
			// stream that can never fire, and the handler blocks on
			// ctx.Done() for the full request lifetime — visible as endless
			// exactly-30s POST /mcp requests in the log.
			Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
		},
	)

	registerClusterTools(server, deps)
	registerNodeTools(server, deps)
	registerJobTools(server, deps)
	registerSearchTool(server, deps)

	return server
}

// NewHandler returns an http.Handler serving the MCP server over the
// streamable HTTP transport. Stateless mode: every request is self-contained,
// so no server-side session state must survive restarts.
func NewHandler(deps Dependencies) http.Handler {
	server := NewServer(deps)
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{
		Stateless: true,
		// gin already logs every /mcp request line; this adds the JSON-RPC
		// method inside it (e.g. tools/call) at debug level, so an operator
		// can tell idle protocol traffic from actual tool use.
		OnRequestSummary: func(ctx context.Context, summary mcp.StreamableHTTPRequestSummary) {
			switch {
			case summary.IsNotification:
				log.Debugf("[MCP] notification %s", summary.Method)
			case summary.IsResponse:
				// responses carry no method, only the id
				log.Debugf("[MCP] response (id %v)", summary.RequestID.Raw())
			default:
				log.Debugf("[MCP] request %s (id %v)", summary.Method, summary.RequestID.Raw())
			}
		},
	})
}

// version tracks the gnt-cc release the MCP server is built into. Bump it
// alongside the swagger @version in main.go.
const version = "0.0"
