package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// waitTimeout bounds a single RAPI wait request. Ganeti's rlib2 waits
// internally for ~10s (_WFJC_TIMEOUT) and then answers with
// "not changed"; our own (longer) timeout is the safety net that keeps
// a parked connection from hanging forever.
const waitTimeout = 30 * time.Second

type waitRequestBody struct {
	Fields             []string   `json:"fields"`
	PreviousJobInfo    []string   `json:"previous_job_info"`
	PreviousLogSerial  int        `json:"previous_log_serial"`
}

type waitResponseBody struct {
	JobInfo    []interface{}    `json:"job_info"`
	LogEntries [][]interface{} `json:"log_entries"`
}

// WaitForJobChangeOnce performs one blocking GET /2/jobs/<id>/wait call.
// Ganeti answers as soon as the job's status (or log serial) advances,
// or with job_info == null after its internal timeout if nothing
// changed. previousJobInfo/previousSerial are the cursor from the last
// call (empty/0 for the first call).
//
// The returned JobInfo carries only the requested fields (id, status,
// summary); callers treat a nil result as "no change / retry".
func WaitForJobChangeOnce(ctx context.Context, client RAPIReader, clusterName string, jobID int, previousJobInfo []string, previousSerial int) (changed bool, info *JobInfo, logSerial int, err error) {
	body, err := json.Marshal(waitRequestBody{
		Fields:            []string{"id", "status", "summary"},
		PreviousJobInfo:  previousJobInfo,
		PreviousLogSerial: previousSerial,
	})
	if err != nil {
		return false, nil, 0, err
	}

	slug := fmt.Sprintf("/2/jobs/%d/wait", jobID)
	response, err := client.GetWithBody(ctx, clusterName, slug, "application/json", body)
	if err != nil {
		return false, nil, 0, err
	}

	if response.Status == http.StatusNotFound {
		return true, &JobInfo{ID: jobID, Missing: true}, previousSerial, nil
	}
	if response.Status != http.StatusOK {
		return false, nil, 0, fmt.Errorf("GET %s on %s returned status %d", slug, clusterName, response.Status)
	}

	var parsed waitResponseBody
	if err := json.Unmarshal([]byte(response.Body), &parsed); err != nil {
		return false, nil, 0, err
	}
	if parsed.JobInfo == nil {
		// Ganeti signals "no change" with a null job_info
		return false, nil, previousSerial, nil
	}

	info, err = jobInfoFromWaitFields(parsed.JobInfo)
	if err != nil {
		return false, nil, 0, err
	}
	serial := previousSerial
	if len(parsed.LogEntries) > 0 {
		if first, ok := parsed.LogEntries[len(parsed.LogEntries)-1][0].(float64); ok {
			serial = int(first)
		}
	}
	return true, info, serial, nil
}

// jobInfoFromWaitFields maps the positional wait fields back to JobInfo.
func jobInfoFromWaitFields(fields []interface{}) (*JobInfo, error) {
	if len(fields) < 3 {
		return nil, fmt.Errorf("unexpected job_info field count: %d", len(fields))
	}
	id, _ := fields[0].(float64)
	status, _ := fields[1].(string)
	info := &JobInfo{
		ID:     int(id),
		Status: status,
	}
	if summary, ok := fields[2].([]interface{}); ok && len(summary) > 0 {
		if s, ok := summary[0].(string); ok {
			info.Summary = s
		}
	}
	return info, nil
}

// fetchJobsBulk fetches multiple job details in one bulk=1 request and
// filters the result to the requested IDs.
func fetchJobsBulk(ctx context.Context, client RAPIReader, clusterName string, ids []int) ([]JobInfo, error) {
	response, err := client.Get(ctx, clusterName, "/2/jobs?bulk=1")
	if err != nil {
		return nil, err
	}
	if response.Status != http.StatusOK {
		return nil, fmt.Errorf("GET /2/jobs?bulk=1 on %s returned status %d", clusterName, response.Status)
	}

	var jobs []rapiJobFields
	if err := json.Unmarshal([]byte(response.Body), &jobs); err != nil {
		return nil, err
	}

	wanted := make(map[int]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}

	out := make([]JobInfo, 0, len(ids))
	for i := range jobs {
		if !wanted[jobs[i].ID] {
			continue
		}
		info, err := jobInfoFromRapiFields(&jobs[i])
		if err != nil {
			return nil, err
		}
		out = append(out, info)
	}
	return out, nil
}

func jobInfoFromRapiFields(job *rapiJobFields) (JobInfo, error) {
	info := JobInfo{
		ID:         job.ID,
		Status:     job.Status,
		Summary:    firstOr(job.Summary, ""),
		ReceivedAt: firstTsOr(job.ReceivedTs),
	}
	if len(job.StartTs) > 0 {
		ts := firstTsOr(job.StartTs)
		info.StartedAt = &ts
	}
	if len(job.EndTs) > 0 {
		ts := firstTsOr(job.EndTs)
		info.EndedAt = &ts
	}
	return info, nil
}
