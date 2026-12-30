package services

import (
	"context"
	"fmt"
	"gnt-cc/model"
	"sort"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

type ResourcesService struct {
	ClusterRepository  clusterRepository
	InstanceRepository instanceRepository
	NodeRepository     nodeRepository
}

type clusterResources struct {
	instances   []string
	nodes       []string
	clusterName string
}

func (s *ResourcesService) CollectAll(ctx context.Context) CollectResults {
	clusterNames := s.ClusterRepository.GetAllNames()
	channel := make(chan clusterResources)
	var wg sync.WaitGroup

	results := CollectResults{
		Nodes:     []model.ClusterResource{},
		Instances: []model.ClusterResource{},
		Clusters:  []model.Resource{},
	}

	for _, cluster := range clusterNames {
		wg.Add(1)
		go s.asyncCollectFromCluster(ctx, cluster, channel, &wg)

		results.Clusters = append(results.Clusters, model.Resource{
			Name: cluster,
		})
	}

	go func() {
		wg.Wait()
		close(channel)
	}()

	for r := range channel {
		for _, name := range r.instances {
			results.Instances = append(results.Instances, model.ClusterResource{
				Name:        name,
				ClusterName: r.clusterName,
			})
		}

		for _, name := range r.nodes {
			results.Nodes = append(results.Nodes, model.ClusterResource{
				Name:        name,
				ClusterName: r.clusterName,
			})
		}
	}

	sortResourcesAlphabeticallyInPlace(results.Instances)
	sortResourcesAlphabeticallyInPlace(results.Nodes)

	return results
}

func sortResourcesAlphabeticallyInPlace(resources []model.ClusterResource) {
	sort.Slice(resources, func(i int, j int) bool {
		if resources[i].Name == resources[j].Name {
			return resources[i].ClusterName < resources[j].ClusterName
		}
		return resources[i].Name < resources[j].Name
	})
}

// collectTimeout bounds how long a single cluster may contribute to a
// CollectAll run. One unresponsive cluster must not stall the whole
// fan-out: it is skipped and logged, the remaining clusters still answer.
const collectTimeout = 3 * time.Second

func (s *ResourcesService) asyncCollectFromCluster(ctx context.Context, clusterName string, c chan clusterResources, wg *sync.WaitGroup) {
	defer wg.Done()

	ctx, cancel := context.WithTimeout(ctx, collectTimeout)
	defer cancel()

	results, err := s.collectFromCluster(ctx, clusterName)

	if err != nil {
		log.WithFields(log.Fields{"cluster": clusterName, "error": err}).
			Warn("skipping cluster in resource collection")
	} else {
		c <- results
	}
}

func (s *ResourcesService) collectFromCluster(ctx context.Context, clusterName string) (clusterResources, error) {
	instances, durationInstances, err := collectResourcesFromCluster(ctx, clusterName, s.InstanceRepository.GetAllNames)

	if err != nil {
		return clusterResources{}, fmt.Errorf("cannot collect instances from cluster %s: %w", clusterName, err)
	}

	nodes, durationNodes, err := collectResourcesFromCluster(ctx, clusterName, s.NodeRepository.GetAllNames)

	if err != nil {
		return clusterResources{}, fmt.Errorf("cannot collect nodes from cluster %s: %w", clusterName, err)
	}

	log.Debugf("collected resources from cluster %s: Instances %s, Nodes: %s", clusterName, durationInstances, durationNodes)

	return clusterResources{
		instances:   instances,
		nodes:       nodes,
		clusterName: clusterName,
	}, nil

}

func collectResourcesFromCluster(ctx context.Context, clusterName string, method func(context.Context, string) ([]string, error)) ([]string, time.Duration, error) {
	t1 := time.Now()

	names, err := method(ctx, clusterName)

	if err != nil {
		return []string{}, time.Since(t1), err
	}

	return names, time.Since(t1), nil
}
