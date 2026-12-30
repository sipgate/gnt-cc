package jobs

import (
	"context"

	"gnt-cc/rapi_client"
)

// rapiAdapter exposes the RAPI client with the signature the jobs
// package needs. It exists so the jobs package can be tested with a
// simple interface instead of the concrete client.
type rapiAdapter struct {
	client rapi_client.Client
}

func NewRAPIAdapter(client rapi_client.Client) RAPIReader {
	return &rapiAdapter{client: client}
}

func (a *rapiAdapter) Get(ctx context.Context, clusterName string, slug string) (Response, error) {
	// mark as poller-originated so rapi_client logs failures at debug
	// level; the poller logs its own state transitions instead
	response, err := a.client.Get(rapi_client.PollingContext(ctx), clusterName, slug)
	if err != nil {
		return Response{}, err
	}
	return Response{Status: response.Status, Body: response.Body}, nil
}

func (a *rapiAdapter) GetWithBody(ctx context.Context, clusterName string, slug string, contentType string, body []byte) (Response, error) {
	response, err := a.client.GetWithBody(rapi_client.PollingContext(ctx), clusterName, slug, contentType, body)
	if err != nil {
		return Response{}, err
	}
	return Response{Status: response.Status, Body: response.Body}, nil
}
