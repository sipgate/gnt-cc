package mcp

import (
	"context"

	"gnt-cc/config"
	"gnt-cc/model"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerClusterTools(server *mcp.Server, deps Dependencies) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_clusters",
		Description: "List all Ganeti clusters configured in gnt-cc, with hostname and description. Call this first to discover cluster names for the other tools.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		configClusters := config.Get().Clusters
		clusters := make([]model.GntCluster, len(configClusters))
		for i, cluster := range configClusters {
			clusters[i] = model.GntCluster{
				Name:        cluster.Name,
				Hostname:    cluster.Hostname,
				Description: cluster.Description,
				Port:        cluster.Port,
			}
		}
		return textResult(clusters), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_cluster",
		Description: "Get information about a single cluster: node/instance counts, total CPU and memory, and the master node name.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args clusterArgs) (*mcp.CallToolResult, any, error) {
		if !config.ClusterExists(args.Cluster) {
			return errorResult(notFoundError{message: "cluster '" + args.Cluster + "' not found"}), nil, nil
		}

		nodes, err := deps.NodeRepository.GetAll(ctx, args.Cluster)
		if err != nil {
			return errorResult(err), nil, nil
		}

		instances, err := deps.InstanceRepository.GetAll(ctx, args.Cluster)
		if err != nil {
			return errorResult(err), nil, nil
		}

		var master string
		stats := model.StatisticsResponse{}
		for _, node := range nodes {
			stats.Nodes.Count++
			stats.Nodes.CPUCount += node.CPUCount
			stats.Nodes.MemoryTotal += node.MemoryTotal
			if node.IsMaster {
				master = node.Name
			}
		}
		for _, instance := range instances {
			stats.Instances.Count++
			stats.Instances.CPUCount += instance.CpuCount
			stats.Instances.MemoryTotal += instance.MemoryTotal
		}
		stats.Master = master

		return textResult(map[string]any{
			"name":      args.Cluster,
			"nodes":     stats.Nodes,
			"instances": stats.Instances,
			"master":    master,
		}), nil, nil
	})
}
