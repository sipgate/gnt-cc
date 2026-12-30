package jobs

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// fakeRAPI implements RAPIReader with scripted responses.
type fakeRAPI struct {
	mu        sync.Mutex
	jobIDs    []int
	jobBodies map[int]string // job ID -> detail body
	calls     map[string]int
	// waitHook allows tests to make the wait endpoint return a specific
	// response for a job ID.
	waitResponses map[int]string
}

func newFakeRAPI(ids []int) *fakeRAPI {
	return &fakeRAPI{
		jobIDs:       ids,
		jobBodies:    map[int]string{},
		waitResponses: map[int]string{},
		calls:        map[string]int{},
	}
}

func (f *fakeRAPI) jobListBody() string {
	body := "["
	for i, id := range f.jobIDs {
		if i > 0 {
			body += ","
		}
		body += fmt.Sprintf(`{"id": %d, "uri": "/2/jobs/%d"}`, id, id)
	}
	return body + "]"
}

func (f *fakeRAPI) Get(ctx context.Context, clusterName string, slug string) (Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[slug]++
	if slug == "/2/jobs" {
		return Response{Status: 200, Body: f.jobListBody()}, nil
	}
	if slug == "/2/jobs?bulk=1" {
		body := "["
		for i, id := range f.jobIDs {
			if i > 0 {
				body += ","
			}
			body += f.jobBodies[id]
			if f.jobBodies[id] == "" {
				body = body[:len(body)]
			}
		}
		return Response{Status: 200, Body: body + "]"}, nil
	}
	var id int
	if _, err := fmt.Sscanf(slug, "/2/jobs/%d", &id); err == nil {
		body, ok := f.jobBodies[id]
		if !ok {
			return Response{Status: 404, Body: ""}, nil
		}
		return Response{Status: 200, Body: body}, nil
	}
	return Response{Status: 404, Body: ""}, nil
}

func (f *fakeRAPI) GetWithBody(ctx context.Context, clusterName string, slug string, contentType string, body []byte) (Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[slug]++
	var id int
	if _, err := fmt.Sscanf(slug, "/2/jobs/%d/wait", &id); err == nil {
		if resp, ok := f.waitResponses[id]; ok {
			return Response{Status: 200, Body: resp}, nil
		}
		// default: no change
		return Response{Status: 200, Body: `{"job_info": null, "log_entries": []}`}, nil
	}
	return Response{Status: 404, Body: ""}, nil
}

func (f *fakeRAPI) setRunning(id int, summary string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobIDs = append(f.jobIDs, id)
	f.jobBodies[id] = fmt.Sprintf(`{"id": %d, "status": "running", "summary": ["%s"], "received_ts": [1700000000], "opstatus": ["running"], "ops": [], "oplog": []}`, id, summary)
}

func (f *fakeRAPI) callCount(slug string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[slug]
}

func TestDiffIDs(t *testing.T) {
	added, removed := DiffIDs([]int{1, 2, 3}, []int{2, 3, 4, 5})
	assert.Equal(t, []int{4, 5}, added)
	assert.Equal(t, []int{1}, removed)

	added, removed = DiffIDs(nil, []int{1})
	assert.Equal(t, []int{1}, added)
	assert.Empty(t, removed)

	added, removed = DiffIDs([]int{1}, nil)
	assert.Empty(t, added)
	assert.Equal(t, []int{1}, removed)

	added, removed = DiffIDs([]int{1, 2}, []int{1, 2})
	assert.Empty(t, added)
	assert.Empty(t, removed)
}

func TestParseJobList(t *testing.T) {
	ids, err := parseJobList(`[{"id": 3, "uri": "/2/jobs/3"}, {"id": 1, "uri": "/2/jobs/1"}]`)
	assert.NoError(t, err)
	assert.Equal(t, []int{1, 3}, ids)

	_, err = parseJobList(`not json`)
	assert.Error(t, err)
}

func TestIsFinished(t *testing.T) {
	assert.True(t, IsFinished("success"))
	assert.True(t, IsFinished("error"))
	assert.True(t, IsFinished("canceled"))
	assert.True(t, IsFinished("cancelled"))
	assert.False(t, IsFinished("running"))
	assert.False(t, IsFinished("queued"))
	assert.False(t, IsFinished("waiting"))
}

func TestPollerEmitsAddedEvent(t *testing.T) {
	rapi := newFakeRAPI([]int{1, 2, 3})
	rapi.jobBodies[1] = `{"id": 1, "status": "success", "summary": ["INSTANCE_CREATE(homer)"], "received_ts": [1700000000]}`
	rapi.jobBodies[2] = `{"id": 2, "status": "success", "summary": ["NODE_ADD(node2)"], "received_ts": [1700000000]}`
	rapi.jobBodies[3] = `{"id": 3, "status": "success", "summary": ["CLUSTER_POST_INIT"], "received_ts": [1700000000]}`

	var mu sync.Mutex
	events := []Event{}
	poller := NewPoller("test-cluster", rapi, func(e Event) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, e)
	}, 50*time.Millisecond)

	poller.Acquire()
	defer poller.Release()

	waitFor(t, 500*time.Millisecond, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(events) >= 3
	})

	mu.Lock()
	defer mu.Unlock()
	byType := map[EventType]int{}
	for _, e := range events {
		byType[e.Type]++
	}
	assert.Equal(t, 3, byType[Added])
	for _, e := range events {
		assert.Equal(t, "test-cluster", e.Cluster)
		assert.NotNil(t, e.Job)
	}
}

func TestPollerEmitsNewJobOnNextPoll(t *testing.T) {
	rapi := newFakeRAPI([]int{1})
	rapi.jobBodies[1] = `{"id": 1, "status": "success", "summary": ["CLUSTER_POST_INIT"], "received_ts": [1700000000]}`

	var mu sync.Mutex
	events := []Event{}
	poller := NewPoller("test-cluster", rapi, func(e Event) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, e)
	}, 50*time.Millisecond)

	poller.Acquire()
	defer poller.Release()

	waitFor(t, 500*time.Millisecond, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(events) >= 1
	})

	rapi.setRunning(2, "INSTANCE_STARTUP(homer)")

	waitFor(t, 2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		for _, e := range events {
			if e.Type == Added && e.JobID == 2 {
				return true
			}
		}
		return false
	})

	mu.Lock()
	defer mu.Unlock()
	var added *Event
	for i, e := range events {
		if e.Type == Added && e.JobID == 2 {
			added = &events[i]
			break
		}
	}
	if assert.NotNil(t, added) {
		assert.Equal(t, "running", added.Job.Status)
		assert.Equal(t, "INSTANCE_STARTUP(homer)", added.Job.Summary)
	}
}

func TestHubStartsAndStopsPollers(t *testing.T) {
	rapi := newFakeRAPI([]int{})
	hub := NewHub(rapi, 20*time.Millisecond)

	ch := hub.Subscribe([]string{"a", "b"})
	assert.Equal(t, 2, len(hub.pollers))

	hub.Unsubscribe(ch)
	assert.Eventually(t, func() bool {
		hub.mu.Lock()
		defer hub.mu.Unlock()
		for _, p := range hub.pollers {
			p.mu.Lock()
			stopped := p.cancel == nil
			p.mu.Unlock()
			if !stopped {
				return false
			}
		}
		return true
	}, time.Second, 5*time.Millisecond)
}

func TestHubDeliversOnlyToSubscribedCluster(t *testing.T) {
	rapi := newFakeRAPI([]int{})
	hub := NewHub(rapi, 20*time.Millisecond)

	chA := hub.Subscribe([]string{"a"})
	chB := hub.Subscribe([]string{"b"})
	defer hub.Unsubscribe(chA)
	defer hub.Unsubscribe(chB)

	hub.broadcast(Event{Cluster: "a", Type: Added, JobID: 1})

	select {
	case e := <-chA:
		assert.Equal(t, 1, e.JobID)
	default:
		t.Fatal("event for cluster a not delivered")
	}
	select {
	case <-chB:
		t.Fatal("event for cluster a delivered to b subscriber")
	default:
	}
}

func TestHubDropsEventsWhenListenerFull(t *testing.T) {
	rapi := newFakeRAPI([]int{})
	hub := NewHub(rapi, 20*time.Millisecond)

	ch := hub.Subscribe([]string{"a"})
	defer hub.Unsubscribe(ch)

	for i := range 100 {
		hub.broadcast(Event{Cluster: "a", Type: Added, JobID: i})
	}
	// must not block or panic
}

// waitFor polls cond until it returns true or the timeout is reached.
func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestPollerRestartKeepsSingleRateAndDeliversEvents(t *testing.T) {
	rapi := newFakeRAPI([]int{1})
	rapi.jobBodies[1] = `{"id": 1, "status": "success", "summary": ["CLUSTER_POST_INIT"], "received_ts": [1700000000]}`

	var mu sync.Mutex
	events := []Event{}
	notify := func(e Event) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, e)
	}
	poller := NewPoller("test-cluster", rapi, notify, 50*time.Millisecond)

	// subscribe -> unsubscribe -> immediately re-subscribe
	poller.Acquire()
	waitFor(t, time.Second, func() bool {
		return rapi.callCount("/2/jobs") >= 2
	})
	poller.Release()
	poller.Acquire()
	defer poller.Release()

	// let it poll for a while
	time.Sleep(600 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	// the draining first generation must not double the poll rate:
	// ~600ms at 50ms interval plus the initial burst -> well below
	// what two concurrent pollers would produce over the same window
	polls := rapi.callCount("/2/jobs")
	assert.Less(t, polls, 30, "poll rate suggests two concurrent pollers: %d", polls)
	assert.Greater(t, len(events), 0, "no events after restart")
}

func TestWaiterTreatsNoChangeAsRetry(t *testing.T) {
	rapi := newFakeRAPI([]int{1, 2})
	rapi.jobBodies[1] = `{"id": 1, "status": "success", "summary": ["CLUSTER_POST_INIT"], "received_ts": [1700000000]}`
	// job 2 stays unfinished; the wait endpoint answers "no change"
	// (job_info null) forever
	rapi.jobBodies[2] = `{"id": 2, "status": "running", "summary": ["INSTANCE_STARTUP(homer)"], "received_ts": [1700000000]}`
	rapi.waitResponses[2] = `{"job_info": null, "log_entries": []}`

	var mu sync.Mutex
	runningEvents := 0
	poller := NewPoller("test-cluster", rapi, func(e Event) {
		mu.Lock()
		defer mu.Unlock()
		if e.JobID == 2 && e.Type == Added {
			runningEvents++
		}
	}, 50*time.Millisecond)

	poller.Acquire()
	defer poller.Release()

	// the waiter must survive repeated "no change" responses without
	// dying and without spinning: give it time for several cycles
	time.Sleep(700 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	assert.Greater(t, runningEvents, 0, "unfinished job was not reported")
	// no-change loops must not hammer the wait endpoint: with 1s+ backoff
	// steps, a handful of calls is the ceiling for this window
	assert.LessOrEqual(t, rapi.callCount("/2/jobs/2/wait"), 3,
		"wait endpoint called too often for continuous no-change answers: %d",
		rapi.callCount("/2/jobs/2/wait"))
}
