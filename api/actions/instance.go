package actions

import (
	"context"
	"fmt"
	"gnt-cc/rapi_client"
	"strconv"
	"strings"
)

type rapiActionToMethodMap map[string](func(context.Context, string, string, interface{}) (rapi_client.Response, error))

type InstanceActions struct {
	RAPIClient rapi_client.Client
}

// PerformSimpleInstanceAction triggers a state-changing instance action on
// the cluster. body is passed through to RAPI verbatim and must be nil or
// a JSON-marshalable value; only "shutdown" accepts a body
// ({"timeout": seconds}, 0 = kill the hypervisor process immediately).
func (actions *InstanceActions) PerformSimpleInstanceAction(ctx context.Context, clusterName string, instanceName string, rapiAction string, body interface{}) (int, error) {
	rapiActionToMethodMapping := rapiActionToMethodMap{
		"startup":  actions.RAPIClient.Put,
		"reboot":   actions.RAPIClient.Post,
		"shutdown": actions.RAPIClient.Put,
		"migrate":  actions.RAPIClient.Put,
		"failover": actions.RAPIClient.Put,
	}

	rapiMethod, exists := rapiActionToMethodMapping[rapiAction]

	if !exists {
		return 0, fmt.Errorf("cannot find rapiClient function for action '%s'", rapiAction)
	}

	slug := fmt.Sprintf("/2/instances/%s/%s", instanceName, rapiAction)
	response, err := rapiMethod(ctx, clusterName, slug, body)

	if err != nil {
		return 0, err
	}

	jobID, err := strconv.Atoi(strings.TrimSpace(response.Body))

	if err != nil {
		return 0, fmt.Errorf("cannot parse RAPI response")
	}

	return jobID, nil
}
