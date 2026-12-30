package mcp

import (
	"context"
	"encoding/json"
	"strconv"

	"gnt-cc/model"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerJobTools(server *mcp.Server, deps Dependencies) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_jobs",
		Description: "List the most recent jobs of a cluster, newest first: ID, summary (the Ganeti operation), status, and received/started/ended timestamps (Unix seconds). Use get_job for the full log of one job.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args jobListArgs) (*mcp.CallToolResult, any, error) {
		jobs, err := deps.JobRepository.GetAll(ctx, args.Cluster)
		if err != nil {
			return errorResult(err), nil, nil
		}

		// RAPI returns jobs oldest-first; agents care about recent ones.
		limit := firstLimit(args.firstLimitBounds)
		if len(jobs) > limit {
			jobs = jobs[len(jobs)-limit:]
		}
		reverse(jobs)
		return textResult(jobs), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_job",
		Description: "Get one job with its full operation log: ID, summary, status, timestamps, and per-step log messages.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args jobArgs) (*mcp.CallToolResult, any, error) {
		result, err := deps.JobRepository.Get(ctx, args.Cluster, strconv.Itoa(args.Job))
		if err != nil {
			return errorResult(err), nil, nil
		}
		if !result.Found {
			return errorResult(notFoundError{message: "job not found"}), nil, nil
		}
		return textResult(result.Job), nil, nil
	})
}

type (
	jobListArgs struct {
		Cluster string `json:"cluster" jsonschema:"name of the Ganeti cluster"`
		firstLimitBounds
	}
	jobArgs struct {
		Cluster string `json:"cluster" jsonschema:"name of the Ganeti cluster"`
		Job     int    `json:"job" jsonschema:"ID of the job"`
	}
)

func reverse(jobs []model.GntJob) {
	for i, j := 0, len(jobs)-1; i < j; i, j = i+1, j-1 {
		jobs[i], jobs[j] = jobs[j], jobs[i]
	}
}

// marshalIndented renders tool results as pretty-printed JSON. MCP text
// content is what the model reads; indentation keeps nested cluster data
// legible without costing correctness.
func marshalIndented(value any) (string, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}
