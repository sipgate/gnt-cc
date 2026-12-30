package rapi_client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	log "github.com/sirupsen/logrus"
)

// Get performs a GET request against a cluster's RAPI. The context
// carries cancellation, the request ID for log correlation and the
// polling marker; controllers pass their request context, the job
// poller a PollingContext.
func (client rapiClient) Get(ctx context.Context, clusterName string, slug string) (Response, error) {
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

// pollingCtxKey marks a request as originating from the background job
// poller. Poller requests run on a 2s ticker per cluster, so a down
// Ganeti master would flood warning-level logs; the poller handles its
// failures separately (state-change logging in jobs.Poller).
type pollingCtxKeyType struct{}

var pollingCtxKey pollingCtxKeyType

// PollingContext returns a context that marks RAPI requests made
// through it as poller-originated. Their failures are logged at debug
// level here; the poller logs its own state transitions.
func PollingContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, pollingCtxKey, struct{}{})
}

// requestIDCtxKey carries the gnt-cc request ID through the call
// chain into do(), so outgoing RAPI calls correlate with the gin
// access log and the request-scoped logrus lines.
type requestIDCtxKeyType struct{}

var requestIDCtxKey requestIDCtxKeyType

// WithRequestID returns a context that tags all RAPI requests made
// through it with the given request ID for log correlation.
func WithRequestID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDCtxKey, id)
}

// do executes the request and logs it at debug level in the same shape
// as gin's request log (timestamp | status | duration | cluster |
// method slug), so logLevel: debug makes every outgoing RAPI call
// visible next to the requests that triggered it.
// Transport errors and non-2xx statuses of user-initiated requests
// are promoted to warning: a broken Ganeti master then surfaces once
// per triggering request, not on the poller's ticker.
func (client rapiClient) do(clusterName, method, slug string, request *http.Request) (*http.Response, error) {
	start := time.Now()
	httpResponse, err := client.http.Do(request)
	duration := time.Since(start)

	status := 0
	if err == nil {
		status = httpResponse.StatusCode
	}

	fields := log.Fields{
		"status":   status,
		"duration": formatDuration(duration),
		"cluster":  clusterName,
		"method":   method,
		"slug":     slug,
	}
	if id, ok := request.Context().Value(requestIDCtxKey).(string); ok {
		fields["request"] = id
	}
	log.WithFields(fields).Debug("RAPI request")

	if request.Context().Value(pollingCtxKey) != nil {
		return httpResponse, err
	}

	if err != nil {
		delete(fields, "duration")
		fields["error"] = err
		log.WithFields(fields).Warn("RAPI request failed")
	} else if isBackendProblem(status) {
		log.WithFields(fields).Warn("RAPI returned error status")
	}

	return httpResponse, err
}

// formatDuration renders a duration with two decimal places in
// milliseconds, matching the precision of gin's request log.
func formatDuration(d time.Duration) string {
	return fmt.Sprintf("%.2fms", float64(d.Microseconds())/1000)
}

// isBackendProblem reports whether a non-2xx RAPI status indicates a
// problem on the Ganeti side. 404 is excluded: repositories treat it as
// a legitimate "not found" result (e.g. InstanceRepository.Get returns
// Found:false). 401/403 mean the configured RAPI credentials are wrong
// or lack permissions; 5xx is a backend failure.
func isBackendProblem(status int) bool {
	return status == 401 || status == 403 || status >= 500
}

func (client rapiClient) Post(ctx context.Context, clusterName string, slug string, body interface{}) (Response, error) {
	return client.modify(ctx, clusterName, slug, body, http.MethodPost)
}

func (client rapiClient) Put(ctx context.Context, clusterName string, slug string, body interface{}) (Response, error) {
	return client.modify(ctx, clusterName, slug, body, http.MethodPut)
}

func (client rapiClient) modify(ctx context.Context, clusterName string, slug string, body interface{}, method string) (Response, error) {
	clusterURL, exists := client.clusterUrls[clusterName]

	if !exists {
		return Response{}, fmt.Errorf("cluster not found: %s", clusterName)
	}

	jsonBody, err := json.Marshal(body)

	if err != nil {
		return Response{}, fmt.Errorf("could not prepare request: %s", err)
	}

	request, err := http.NewRequestWithContext(
		ctx,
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
