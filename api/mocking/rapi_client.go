package mocking

import (
	"context"
	"gnt-cc/rapi_client"

	"github.com/stretchr/testify/mock"
)

type MockRAPIClient struct {
	mock.Mock
}

func NewRAPIClient() *MockRAPIClient {
	return new(MockRAPIClient)
}

func (mock *MockRAPIClient) Get(clusterName string, slug string) (rapi_client.Response, error) {
	args := mock.Called(clusterName, slug)

	return args.Get(0).(rapi_client.Response), args.Error(1)
}

func (mock *MockRAPIClient) Post(clusterName string, slug string, body interface{}) (rapi_client.Response, error) {
	args := mock.Called(clusterName, slug, body)

	return args.Get(0).(rapi_client.Response), args.Error(1)
}

func (mock *MockRAPIClient) Put(clusterName string, slug string, body interface{}) (rapi_client.Response, error) {
	args := mock.Called(clusterName, slug, body)

	return args.Get(0).(rapi_client.Response), args.Error(1)
}

func (mock *MockRAPIClient) GetContext(ctx context.Context, clusterName string, slug string) (rapi_client.Response, error) {
	args := mock.Called(clusterName, slug)

	return args.Get(0).(rapi_client.Response), args.Error(1)
}

func (mock *MockRAPIClient) GetWithBody(ctx context.Context, clusterName string, slug string, contentType string, body []byte) (rapi_client.Response, error) {
	args := mock.Called(clusterName, slug, body)

	return args.Get(0).(rapi_client.Response), args.Error(1)
}
