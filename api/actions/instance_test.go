package actions_test

import (
	"context"
	"errors"
	"gnt-cc/actions"
	"gnt-cc/mocking"
	"gnt-cc/rapi_client"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

var rapiActions = []string{
	"startup",
	"reboot",
	"shutdown",
}

func TestInstanceMethodReturnsError_WhenRAPIReturnsError(t *testing.T) {
	client := mocking.NewRAPIClient()
	client.On("Post", "testClusterName", mock.Anything, mock.Anything).
		Return(rapi_client.Response{}, errors.New("expected error"))
	client.On("Put", "testClusterName", mock.Anything, mock.Anything).
		Return(rapi_client.Response{}, errors.New("expected error"))

	actions := actions.InstanceActions{RAPIClient: client}

	for _, rapiAction := range rapiActions {
		_, err := actions.PerformSimpleInstanceAction(context.Background(), "testClusterName", "testInstanceName", rapiAction, nil)
		assert.EqualError(t, err, "expected error")
	}
}

func TestRAPIEndpointIsCalled_WhenInvokingInstanceMethod(t *testing.T) {
	client := mocking.NewRAPIClient()
	client.On("Put", "testClusterName", "/2/instances/testInstanceName/startup", mock.Anything).
		Once().Return(rapi_client.Response{
		Body: "423458",
	}, nil)
	client.On("Post", "testClusterName", "/2/instances/testInstanceName/reboot", mock.Anything).
		Once().Return(rapi_client.Response{
		Body: "423458",
	}, nil)
	client.On("Put", "testClusterName", "/2/instances/testInstanceName/shutdown", mock.Anything).
		Once().Return(rapi_client.Response{
		Body: "423458",
	}, nil)

	actions := actions.InstanceActions{RAPIClient: client}

	for _, rapiAction := range rapiActions {
		jobId, err := actions.PerformSimpleInstanceAction(context.Background(), "testClusterName", "testInstanceName", rapiAction, nil)
		assert.Nil(t, err)
		assert.Equal(t, jobId, 423458)
	}
}

func TestShutdownTimeoutIsPassedToRAPI(t *testing.T) {
	client := mocking.NewRAPIClient()
	timeout := 0
	client.On("Put", "testClusterName", "/2/instances/testInstanceName/shutdown", map[string]int{"timeout": timeout}).
		Once().Return(rapi_client.Response{Body: "42"}, nil)

	instanceActions := actions.InstanceActions{RAPIClient: client}

	jobId, err := instanceActions.PerformSimpleInstanceAction(context.Background(), "testClusterName", "testInstanceName", "shutdown", map[string]int{"timeout": timeout})

	assert.Nil(t, err)
	assert.Equal(t, 42, jobId)
	client.AssertExpectations(t)
}
