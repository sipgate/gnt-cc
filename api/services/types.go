package services

import (
	"context"

	"gnt-cc/model"
)

type (
	clusterRepository interface {
		GetAllNames() []string
	}

	instanceRepository interface {
		GetAllNames(ctx context.Context, clusterName string) ([]string, error)
	}

	nodeRepository interface {
		GetAllNames(ctx context.Context, clusterName string) ([]string, error)
	}

	CollectResults struct {
		Instances []model.ClusterResource
		Nodes     []model.ClusterResource
		Clusters  []model.Resource
	}

	resourcesService interface {
		CollectAll(ctx context.Context) CollectResults
	}
)
