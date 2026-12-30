package controllers

import (
	"context"

	"gnt-cc/model"
)

type (
	nodeRepository interface {
		Get(ctx context.Context, clusterName string, nodeName string) (model.NodeResult, error)
		GetAll(ctx context.Context, clusterName string) ([]model.GntNode, error)
	}

	instanceRepository interface {
		Get(ctx context.Context, clusterName string, instanceName string) (model.InstanceResult, error)
		GetAll(ctx context.Context, clusterName string) ([]model.GntInstance, error)
	}

	jobRepository interface {
		GetAll(ctx context.Context, clusterName string) ([]model.GntJob, error)
		Get(ctx context.Context, clusterName, jobID string) (model.JobResult, error)
	}

	instanceActions interface {
		PerformSimpleInstanceAction(ctx context.Context, clusterName string, instanceName string, rapiAction string, body interface{}) (int, error)
	}

	searchService interface {
		Search(ctx context.Context, query string) model.SearchResults
	}
)
