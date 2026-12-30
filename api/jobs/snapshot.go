package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
)

type rapiJobIDEntry struct {
	ID  int    `json:"id"`
	URI string `json:"uri"`
}

type rapiJobFields struct {
	Status     string              `json:"status"`
	ID         int                 `json:"id"`
	StartTs    []int               `json:"start_ts"`
	EndTs      []int               `json:"end_ts"`
	ReceivedTs []int               `json:"received_ts"`
	Summary    []string            `json:"summary"`
	OpStatus   []string            `json:"opstatus"`
	Ops        []interface{}       `json:"ops"`
	OpLog      [][]json.RawMessage `json:"oplog"`
}

// JobInfo is the compact job view carried by events and the SSE stream.
type JobInfo struct {
	ID         int    `json:"id"`
	Cluster    string `json:"clusterName"`
	Status     string `json:"status"`
	Summary    string `json:"summary"`
	ReceivedAt int64  `json:"receivedAt"`
	StartedAt  *int64 `json:"startedAt"`
	EndedAt    *int64 `json:"endedAt"`
	Missing    bool   `json:"-"`
}

// IsFinished reports whether a job status is terminal.
func (j JobInfo) IsFinished() bool {
	return IsFinished(j.Status)
}

// IsFinished reports whether a job status is terminal. Ganeti uses
// success, error, canceled and cancelled (both spellings occur).
func IsFinished(status string) bool {
	switch status {
	case "success", "error", "canceled", "cancelled":
		return true
	}
	return false
}

// DiffIDs returns the IDs in `current` that are not in `previous` and the
// IDs from `previous` that vanished from `current`. Both slices must be
// sorted ascending.
func DiffIDs(previous, current []int) (added, removed []int) {
	var i, j int
	for i < len(previous) && j < len(current) {
		switch {
		case previous[i] < current[j]:
			removed = append(removed, previous[i])
			i++
		case previous[i] > current[j]:
			added = append(added, current[j])
			j++
		default:
			i++
			j++
		}
	}
	for ; i < len(previous); i++ {
		removed = append(removed, previous[i])
	}
	for ; j < len(current); j++ {
		added = append(added, current[j])
	}
	return
}

// parseJobList parses the body of the cheap non-bulk GET /2/jobs
// response (an array of {id, uri} objects in Ganeti 3.0) into a sorted
// ID list.
func parseJobList(body string) ([]int, error) {
	var entries []rapiJobIDEntry
	if err := json.Unmarshal([]byte(body), &entries); err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.ID)
	}
	sort.Ints(ids)
	return ids, nil
}

// FetchJobList retrieves the sorted list of job IDs of a cluster via the
// cheap non-bulk RAPI endpoint. This is the load-critical request: it is
// issued once per cluster (not per user), and Ganeti serializes only the
// ID list, not full job objects.
func FetchJobList(ctx context.Context, client RAPIReader, clusterName string) ([]int, error) {
	response, err := client.Get(ctx, clusterName, "/2/jobs")
	if err != nil {
		return nil, err
	}
	if response.Status != 200 {
		return nil, fmt.Errorf("GET /2/jobs on %s returned status %d", clusterName, response.Status)
	}
	return parseJobList(response.Body)
}

// FetchJobDetails retrieves full details of a single job. Only called for
// jobs that changed, never on the poll loop itself.
func FetchJobDetails(ctx context.Context, client RAPIReader, clusterName string, jobID int) (JobInfo, error) {
	slug := fmt.Sprintf("/2/jobs/%d", jobID)
	response, err := client.Get(ctx, clusterName, slug)
	if err != nil {
		return JobInfo{}, err
	}
	if response.Status == 404 {
		return JobInfo{ID: jobID, Missing: true}, nil
	}
	if response.Status != 200 {
		return JobInfo{}, fmt.Errorf("GET %s on %s returned status %d", slug, clusterName, response.Status)
	}

	var job rapiJobFields
	if err := json.Unmarshal([]byte(response.Body), &job); err != nil {
		return JobInfo{}, err
	}
	info, err := jobInfoFromRapiFields(&job)
	if err != nil {
		return JobInfo{}, err
	}
	info.Cluster = clusterName
	return info, nil
}

func firstOr(values []string, fallback string) string {
	if len(values) == 0 {
		return fallback
	}
	return values[0]
}

func firstTsOr(values []int) int64 {
	if len(values) == 0 {
		return 0
	}
	return int64(values[0])
}
