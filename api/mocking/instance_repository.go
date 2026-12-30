package mocking

import (
	"context"

	"github.com/stretchr/testify/mock"
	"gnt-cc/model"
)

type instanceRepository struct {
	mock.Mock
}

func NewInstanceRepository() *instanceRepository {
	return &instanceRepository{}
}

func (mock *instanceRepository) Get(ctx context.Context, clusterName string, instanceName string) (model.InstanceResult, error) {
	args := mock.Called(clusterName, instanceName)

	return args.Get(0).(model.InstanceResult), args.Error(1)
}

func (mock *instanceRepository) GetAll(ctx context.Context, clusterName string) ([]model.GntInstance, error) {
	args := mock.Called(clusterName)

	return args.Get(0).([]model.GntInstance), args.Error(1)
}

func (mock *instanceRepository) GetAllNames(ctx context.Context, clusterName string) ([]string, error) {
	args := mock.Called(clusterName)
	return args.Get(0).([]string), args.Error(1)
}
