package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestWaitForJobChangeOnceOverHTTP exercises the wait primitive against
// a real HTTP server that mimics Ganeti's /2/jobs/<id>/wait: it asserts
// the GET carries a JSON body with the cursor fields, and verifies the
// JOB_NOTCHANGED (null job_info) and 404 semantics.
func TestWaitForJobChangeOnceOverHTTP(t *testing.T) {
	var waitCalls atomic.Int64
	var lastBody atomic.Value

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("wait must be GET, got %s", r.Method)
		}
		body, readErr := io.ReadAll(r.Body)
		if readErr != nil {
			t.Errorf("reading body: %v", readErr)
		}
		lastBody.Store(string(body))

		if strings.Contains(r.URL.Path, "/2/jobs/99") {
			// unknown/archived job
			w.WriteHeader(404)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/wait") {
			waitCalls.Add(1)
			var payload struct {
				Fields            []string `json:"fields"`
				PreviousJobInfo   []string `json:"previous_job_info"`
				PreviousLogSerial int      `json:"previous_log_serial"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Errorf("wait body is not JSON: %v", err)
				w.WriteHeader(400)
				return
			}
			if len(payload.Fields) == 0 {
				w.WriteHeader(400)
				return
			}
			// first call: report a status change; subsequent: no change
			if payload.PreviousLogSerial == 0 && len(payload.PreviousJobInfo) == 0 {
				fmt.Fprint(w, `{"job_info": [42, "success", ["INSTANCE_STARTUP(homer)"]], "log_entries": [[7, [1798629000], "testing", null]]}`)
				return
			}
			fmt.Fprint(w, `{"job_info": null, "log_entries": []}`)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/2/jobs") {
			fmt.Fprint(w, `[{"id": 42, "uri": "/2/jobs/42"}]`)
			return
		}
		w.WriteHeader(404)
	}))
	defer server.Close()

	client := &httpReaderAdapter{baseURL: server.URL}

	changed, info, serial, err := WaitForJobChangeOnce(context.Background(), client, "c1", 42, nil, 0)
	assert.NoError(t, err)
	assert.True(t, changed)
	assert.NotNil(t, info)
	assert.Equal(t, 42, info.ID)
	assert.Equal(t, "success", info.Status)
	assert.Equal(t, "INSTANCE_STARTUP(homer)", info.Summary)
	assert.Equal(t, 7, serial)

	sent := lastBody.Load().(string)
	assert.Contains(t, sent, `"fields"`)
	assert.Contains(t, sent, `"id"`)
	assert.Contains(t, sent, `"status"`)

	// second call with the cursor: no change
	changed, info, serial, err = WaitForJobChangeOnce(context.Background(), client, "c1", 42, []string{"success"}, 7)
	assert.NoError(t, err)
	assert.False(t, changed)
	assert.Nil(t, info)
	assert.Equal(t, 7, serial)

	// 404 -> missing job
	changed, info, _, err = WaitForJobChangeOnce(context.Background(), client, "c1", 99, nil, 0)
	assert.NoError(t, err)
	assert.True(t, changed)
	assert.NotNil(t, info)
	assert.True(t, info.Missing)
}

type httpReaderAdapter struct {
	baseURL string
}

func (a *httpReaderAdapter) Get(ctx context.Context, clusterName string, slug string) (Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL+slug, nil)
	if err != nil {
		return Response{}, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()
	buf := new(strings.Builder)
	if _, err := io.Copy(buf, resp.Body); err != nil {
		return Response{}, err
	}
	return Response{Status: resp.StatusCode, Body: buf.String()}, nil
}

func (a *httpReaderAdapter) GetWithBody(ctx context.Context, clusterName string, slug string, contentType string, body []byte) (Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL+slug, strings.NewReader(string(body)))
	if err != nil {
		return Response{}, err
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()
	buf := new(strings.Builder)
	if _, err := io.Copy(buf, resp.Body); err != nil {
		return Response{}, err
	}
	return Response{Status: resp.StatusCode, Body: buf.String()}, nil
}
