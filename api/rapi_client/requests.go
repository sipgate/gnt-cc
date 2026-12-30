package rapi_client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// Get performs a GET request against a cluster's RAPI. Prefer
// GetContext so the request can be cancelled (poller shutdown).
func (client rapiClient) Get(clusterName string, slug string) (Response, error) {
	return client.GetContext(context.Background(), clusterName, slug)
}

func (client rapiClient) GetContext(ctx context.Context, clusterName string, slug string) (Response, error) {
	clusterURL, exists := client.clusterUrls[clusterName]

	if !exists {
		return Response{}, fmt.Errorf("cluster not found: %s", clusterName)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, clusterURL+slug, nil)
	if err != nil {
		return Response{}, err
	}

	httpResponse, err := client.do(clusterName, http.MethodGet, slug, request)

	if err != nil {
		return Response{}, err
	}

	return parseRAPIResponse(httpResponse)
}

// GetWithBody performs a GET request with a JSON body. Ganeti's RAPI
// reads wait-endpoint parameters from the request body even on GET.
func (client rapiClient) GetWithBody(ctx context.Context, clusterName string, slug string, contentType string, body []byte) (Response, error) {
	clusterURL, exists := client.clusterUrls[clusterName]

	if !exists {
		return Response{}, fmt.Errorf("cluster not found: %s", clusterName)
	}

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		clusterURL+slug,
		bytes.NewReader(body),
	)
	if err != nil {
		return Response{}, err
	}

	if contentType == "" {
		contentType = "application/json"
	}
	request.Header.Set("Content-Type", contentType)

	httpResponse, err := client.do(clusterName, http.MethodGet, slug, request)
	if err != nil {
		return Response{}, err
	}

	return parseRAPIResponse(httpResponse)
}

func (client rapiClient) do(clusterName, method, slug string, request *http.Request) (*http.Response, error) {
	return client.http.Do(request)
}

func (client rapiClient) Post(clusterName string, slug string, body interface{}) (Response, error) {
	return client.modify(clusterName, slug, body, http.MethodPost)
}

func (client rapiClient) Put(clusterName string, slug string, body interface{}) (Response, error) {
	return client.modify(clusterName, slug, body, http.MethodPut)
}

func (client rapiClient) modify(clusterName string, slug string, body interface{}, method string) (Response, error) {
	clusterURL, exists := client.clusterUrls[clusterName]

	if !exists {
		return Response{}, fmt.Errorf("cluster not found: %s", clusterName)
	}

	jsonBody, err := json.Marshal(body)

	if err != nil {
		return Response{}, fmt.Errorf("could not prepare request: %s", err)
	}

	request, err := http.NewRequest(
		method,
		clusterURL+slug,
		bytes.NewBuffer(jsonBody),
	)

	if err != nil {
		return Response{}, err
	}

	request.Header.Set("Content-Type", "application/json")

	httpResponse, err := client.do(clusterName, method, slug, request)

	if err != nil {
		return Response{}, fmt.Errorf("request error: %s", err)
	}

	return parseRAPIResponse(httpResponse)
}

func parseRAPIResponse(httpResponse *http.Response) (Response, error) {
	defer httpResponse.Body.Close()
	body, err := io.ReadAll(httpResponse.Body)

	if err != nil {
		return Response{}, fmt.Errorf("could not parse RAPI response: %s", err)
	}

	return Response{
		Status: httpResponse.StatusCode,
		Body:   string(body),
	}, nil
}
