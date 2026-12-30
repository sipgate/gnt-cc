package mcp

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// defaultListLimit caps every list tool's result size. Ganeti clusters can
// hold thousands of jobs and instances; MCP clients truncate large tool
// outputs, so callers wanting more must narrow their query.
const defaultListLimit = 50

type (

	// firstLimitBounds clamps a requested list limit to [1, defaultListLimit].
	firstLimitBounds struct {
		Limit int `json:"limit,omitempty" jsonschema:"maximum number of entries to return (default 50)"`
	}
)

func firstLimit(args firstLimitBounds) int {
	if args.Limit <= 0 || args.Limit > defaultListLimit {
		return defaultListLimit
	}
	return args.Limit
}

// textResult renders a tool result as JSON text so the model reads one
// coherent document; structuredContent stays unset because the model types
// have no stable machine contract yet.
func textResult(value any) *mcp.CallToolResult {
	data, err := marshalIndented(value)
	if err != nil {
		return errorResult(fmt.Errorf("cannot encode result: %w", err))
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: data}},
	}
}

func errorResult(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}
}

type notFoundError struct{ message string }

func (e notFoundError) Error() string { return e.message }

// clusterNames args shared by every cluster-scoped tool.
type clusterArgs struct {
	Cluster string `json:"cluster" jsonschema:"name of the Ganeti cluster, as returned by list_clusters"`
}

func registerSearchTool(server *mcp.Server, deps Dependencies) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "search",
		Description: "Search clusters, nodes and instances by a case-insensitive name fragment. Returns up to 5 matches per category.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args searchArgs) (*mcp.CallToolResult, any, error) {
		results := deps.SearchService.Search(ctx, args.Query)
		return textResult(results), nil, nil
	})
}

type searchArgs struct {
	Query string `json:"query" jsonschema:"name fragment to search for"`
}

func nodeOrInstanceResult[T any](found bool, resource T, label string) (*mcp.CallToolResult, any, error) {
	if !found {
		return errorResult(notFoundError{message: label + " not found"}), nil, nil
	}
	return textResult(resource), nil, nil
}
