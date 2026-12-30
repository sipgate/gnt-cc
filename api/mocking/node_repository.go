package mocking

import (
	"context"

	"github.com/stretchr/testify/mock"
	"gnt-cc/model"
)

type nodeRepository struct {
	mock.Mock
}

func NewNodeRepository() *nodeRepository {
	return &nodeRepository{}
}

func (mock *nodeRepository) Get(ctx context.Context, clusterName string, nodeName string) (model.NodeResult, error) {
	args := mock.Called(clusterName, nodeName)

	return args.Get(0).(model.NodeResult), args.Error(1)
}

func (mock *nodeRepository) GetAll(ctx context.Context, clusterName string) ([]model.GntNode, error) {
	args := mock.Called(clusterName)

	return args.Get(0).([]model.GntNode), args.Error(1)
}

func (mock *nodeRepository) GetAllNames(ctx context.Context, clusterName string) ([]string, error) {
	args := mock.Called(clusterName)

	return args.Get(0).([]string), args.Error(1)
}
