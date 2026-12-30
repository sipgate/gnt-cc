package services_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"gnt-cc/mocking"
	"gnt-cc/model"
	"gnt-cc/services"
)

// hungInstanceRepository blocks until the passed context is canceled,
// then fails - like a real repository behind an unresponsive cluster.
// Only the configured hung cluster hangs; others answer.
type hungInstanceRepository struct{}

func (hungInstanceRepository) GetAllNames(ctx context.Context, clusterName string) ([]string, error) {
	if clusterName != "hung-cluster" {
		return []string{"ok-instance"}, nil
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

// A cluster that never answers must not stall CollectAll: it is skipped
// and the responsive clusters' resources are still collected. Regression
// test for the search-bar blocking on a single unresponsive cluster.
func TestResourcesService_CollectAll_SkipsUnresponsiveCluster(t *testing.T) {
	clusterRepository := mocking.NewClusterRepository()
	nodeRepository := mocking.NewNodeRepository()

	clusterRepository.On("GetAllNames").Return([]string{"hung-cluster", "ok-cluster"})

	instanceRepository := &hungInstanceRepository{}
	nodeRepository.On("GetAllNames", "ok-cluster").
		Return([]string{"ok-node"}, nil)

	svc := &services.ResourcesService{
		ClusterRepository:  clusterRepository,
		InstanceRepository: instanceRepository,
		NodeRepository:     nodeRepository,
	}

	done := make(chan services.CollectResults, 1)
	go func() {
		done <- svc.CollectAll(context.Background())
	}()

	select {
	case results := <-done:
		// the hung cluster contributed nothing, the rest is intact
		assert.Equal(t, []model.ClusterResource{{Name: "ok-instance", ClusterName: "ok-cluster"}}, results.Instances)
		assert.Equal(t, []model.ClusterResource{{Name: "ok-node", ClusterName: "ok-cluster"}}, results.Nodes)
		assert.Len(t, results.Clusters, 2) // configured clusters are listed regardless
	case <-time.After(6 * time.Second):
		t.Fatal("CollectAll stalled on an unresponsive cluster")
	}

	clusterRepository.AssertExpectations(t)
	nodeRepository.AssertExpectations(t)
}
