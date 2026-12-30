package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerNodeTools(server *mcp.Server, deps Dependencies) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_nodes",
		Description: "List the nodes of a cluster: name, memory/disk capacity and free values, CPU count, group, primary/secondary instance counts, and role flags (master, drained, offline). Use get_node for a single node's instance lists.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args clusterArgs) (*mcp.CallToolResult, any, error) {
		nodes, err := deps.NodeRepository.GetAll(ctx, args.Cluster)
		if err != nil {
			return errorResult(err), nil, nil
		}
		return textResult(nodes), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_node",
		Description: "Get a single node with its capacity, role flags, and the names of the instances it hosts as primary and as secondary.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args nodeArgs) (*mcp.CallToolResult, any, error) {
		result, err := deps.NodeRepository.Get(ctx, args.Cluster, args.Node)
		if err != nil {
			return errorResult(err), nil, nil
		}
		return nodeOrInstanceResult(result.Found, result.Node, "node '"+args.Node+"'")
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_instances",
		Description: "List the instances (VMs) of a cluster: name, primary and secondary nodes, CPU count, memory, and running state. Use get_instance for disks, NICs and hypervisor settings.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args clusterArgs) (*mcp.CallToolResult, any, error) {
		instances, err := deps.InstanceRepository.GetAll(ctx, args.Cluster)
		if err != nil {
			return errorResult(err), nil, nil
		}
		return textResult(instances), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_instance",
		Description: "Get full details of one instance (VM): CPU/memory, disks, NICs, hypervisor and boot settings, tags, OS, and running state.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args instanceArgs) (*mcp.CallToolResult, any, error) {
		result, err := deps.InstanceRepository.Get(ctx, args.Cluster, args.Instance)
		if err != nil {
			return errorResult(err), nil, nil
		}
		return nodeOrInstanceResult(result.Found, result.Instance, "instance '"+args.Instance+"'")
	})
}

type (
	nodeArgs struct {
		Cluster string `json:"cluster" jsonschema:"name of the Ganeti cluster"`
		Node    string `json:"node" jsonschema:"name of the node"`
	}
	instanceArgs struct {
		Cluster  string `json:"cluster" jsonschema:"name of the Ganeti cluster"`
		Instance string `json:"instance" jsonschema:"name of the instance (VM)"`
	}
)
