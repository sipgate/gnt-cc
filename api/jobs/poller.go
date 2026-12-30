package jobs

import (
	"context"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

// RAPIReader is the subset of the RAPI client the poller needs.
// ctx is used to cancel in-flight requests when the poller stops.
type RAPIReader interface {
	Get(ctx context.Context, clusterName string, slug string) (Response, error)
	GetWithBody(ctx context.Context, clusterName string, slug string, contentType string, body []byte) (Response, error)
}

// Response mirrors rapi_client.Response.
type Response struct {
	Status int
	Body   string
}

// Subscriber receives change events for a single cluster.
type Subscriber interface {
	Notify(event Event)
}

// Event describes a change observed on a cluster's job queue.
type Event struct {
	Cluster string
	Type    EventType
	// JobID is set for Added/Removed/Updated.
	JobID int
	// Job carries full details; set for Added/Updated (unless the job is
	// missing/archived, then only JobID is meaningful).
	Job *JobInfo
}

type EventType int

const (
	Added EventType = iota
	Removed
	Updated
)

func (e Event) IsFinished() bool {
	return e.Job != nil && IsFinished(e.Job.Status)
}

// Poller watches a single cluster's job queue for changes. One Poller per
// cluster, shared by all connected frontend sessions (refcounted via
// Acquire/Release).
type Poller struct {
	cluster string
	client  RAPIReader

	mu           sync.Mutex
	refCount     int
	cancel       context.CancelFunc
	knownIDs     []int
	trackedJobs  map[int]string // job ID -> last seen status
	needsDetails map[int]bool
	waiters      map[int]struct{}
	// failing tracks whether the last poll attempt errored, so a
	// persistently down cluster logs one warning on state change
	// (failure start, recovery) instead of one per 2s tick
	failing      bool
	pollInterval time.Duration
	notify       func(Event)
}

func NewPoller(cluster string, client RAPIReader, notify func(Event), pollInterval time.Duration) *Poller {
	return &Poller{
		cluster:      cluster,
		client:       client,
		trackedJobs:  make(map[int]string),
		needsDetails: make(map[int]bool),
		waiters:      make(map[int]struct{}),
		pollInterval: pollInterval,
		notify:       notify,
	}
}

// Acquire registers interest in this cluster's events. The first
// Acquire starts the poll loop; the last Release stops it.
func (p *Poller) Acquire() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.refCount++
	if p.cancel == nil {
		log.WithFields(log.Fields{"cluster": p.cluster}).Info("polling started")
		p.failing = false
		p.knownIDs = nil
		p.trackedJobs = make(map[int]string)
		// waiters entries belong to the old generation; without the
		// clear a draining old waiter would suppress its replacement
		p.waiters = make(map[int]struct{})
		p.needsDetails = make(map[int]bool)
		// the context is owned by this poll generation; cancel is
		// stored so Release can stop it. No channel is ever closed
		// and recreated, so a draining run() cannot be confused
		// with the next generation.
		ctx, cancel := context.WithCancel(context.Background())
		p.cancel = cancel
		go p.run(ctx)
	}
}

// Release drops one interest registration. Once the refcount reaches
// zero the poll loop (and all requests it issued) are cancelled.
func (p *Poller) Release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.refCount > 0 {
		p.refCount--
	}
	if p.refCount == 0 && p.cancel != nil {
		p.cancel()
		p.cancel = nil
		log.WithFields(log.Fields{"cluster": p.cluster}).Info("polling stopped")
	}
}

// run executes the poll loop until its context is cancelled.
func (p *Poller) run(ctx context.Context) {
	p.pollOnce(ctx)
	ticker := time.NewTicker(p.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.pollOnce(ctx)
		}
	}
}

// pollOnce fetches the job ID list, diffs it against the previous state
// and emits events for new/removed/changed jobs. Detail fetches happen
// only for jobs that are new or whose status changed.
func (p *Poller) pollOnce(ctx context.Context) {
	ids, err := FetchJobList(ctx, p.client, p.cluster)
	if err != nil {
		if ctx.Err() == nil {
			p.markFailing(err)
			log.WithFields(log.Fields{"cluster": p.cluster, "error": err}).
				Debug("job list poll failed")
		}
		return
	}
	p.markRecovered()

	p.mu.Lock()
	previous := p.knownIDs
	p.mu.Unlock()

	added, removed := DiffIDs(previous, ids)

	for _, id := range removed {
		p.mu.Lock()
		delete(p.trackedJobs, id)
		delete(p.needsDetails, id)
		p.mu.Unlock()
		p.notify(Event{Cluster: p.cluster, Type: Removed, JobID: id})
	}

	if len(added) > 0 {
		// fetch details in a burst: for multiple new jobs one bulk
		// request is cheaper than N individual ones
		infos, err := p.fetchJobInfos(ctx, added)
		if err != nil {
			log.WithFields(log.Fields{"cluster": p.cluster, "error": err}).Debug("job detail fetch failed")
			return
		}
		for _, info := range infos {
			p.mu.Lock()
			p.trackedJobs[info.ID] = info.Status
			p.mu.Unlock()
			job := info
			p.notify(Event{Cluster: p.cluster, Type: Added, JobID: info.ID, Job: &job})
			if !IsFinished(info.Status) {
				p.mu.Lock()
				p.needsDetails[info.ID] = true
				p.mu.Unlock()
			}
		}
	}

	p.mu.Lock()
	p.knownIDs = ids
	p.mu.Unlock()

	p.checkUnfinishedJobs(ctx)
}

// checkUnfinishedJobs re-checks tracked unfinished jobs cheaply via the
// wait endpoint: the request blocks up to RAPI's internal timeout (~10s)
// and returns immediately once the job changes. One goroutine per job.
func (p *Poller) checkUnfinishedJobs(ctx context.Context) {
	p.mu.Lock()
	ids := make([]int, 0, len(p.needsDetails))
	for id := range p.needsDetails {
		ids = append(ids, id)
	}
	p.mu.Unlock()

	for _, id := range ids {
		p.startWaiter(ctx, id)
	}
}

// startWaiter starts a blocking wait request for a job, if one isn't
// already running. The waiter loop runs until the job is finished or
// the poller stops.
func (p *Poller) startWaiter(ctx context.Context, jobID int) {
	p.mu.Lock()
	if _, running := p.waiters[jobID]; running {
		p.mu.Unlock()
		return
	}
	p.waiters[jobID] = struct{}{}
	p.mu.Unlock()

	go func() {
		defer func() {
			p.mu.Lock()
			delete(p.waiters, jobID)
			p.mu.Unlock()
		}()

		var previousInfo []string
		var previousSerial int
		var consecutiveFailures int
		for {
			if ctx.Err() != nil {
				return
			}
			_, info, serial, err := WaitForJobChangeOnce(ctx, p.client, p.cluster, jobID, previousInfo, previousSerial)

			if err != nil {
				if ctx.Err() != nil {
					return // poller stopped mid-request
				}
				// timeouts happen whenever the job sits idle for
				// Ganeti's internal wait window; that is the normal
				// case, so re-issue with the cursor intact. Anything
				// else (e.g. a read-only RAPI account that may not
				// use /wait) gets a bounded retry, then the waiter
				// exits — but the job stays in needsDetails, so
				// each poll cycle re-arms it: against a persistently
				// failing wait endpoint that costs ~1 request per
				// cycle per unfinished job, and it keeps completion
				// detection working once the endpoint recovers.
				consecutiveFailures++
				if consecutiveFailures > 5 {
					log.WithFields(log.Fields{
						"cluster": p.cluster,
						"job":     jobID,
						"error":   err,
					}).Debug("giving up on wait endpoint for job")
					return
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Duration(consecutiveFailures) * time.Second):
				}
				continue
			}
			if info == nil {
				// "no change": re-issue with the cursor intact. A
				// floor delay bounds the loop even against a
				// misbehaving server that answers instantly.
				consecutiveFailures = 0
				select {
				case <-ctx.Done():
					return
				case <-time.After(500 * time.Millisecond):
				}
				continue
			}

			consecutiveFailures = 0
			previousInfo = []string{info.Status}
			previousSerial = serial
			if info.Missing {
				p.notify(Event{Cluster: p.cluster, Type: Removed, JobID: jobID})
				return
			}
			p.mu.Lock()
			last, known := p.trackedJobs[jobID]
			p.trackedJobs[jobID] = info.Status
			p.mu.Unlock()
			if !known || last != info.Status {
				p.notify(Event{Cluster: p.cluster, Type: Updated, JobID: jobID, Job: info})
			}
			if IsFinished(info.Status) {
				p.mu.Lock()
				delete(p.needsDetails, jobID)
				p.mu.Unlock()
				return
			}
		}
	}()
}

// markFailing records a poll failure. The first failure after a run of
// successes emits a warning; subsequent failures stay silent (they are
// still visible at debug level). markRecovered clears the state and
// logs the recovery once.
func (p *Poller) markFailing(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.failing {
		p.failing = true
		log.WithFields(log.Fields{"cluster": p.cluster, "error": err}).
			Warn("job queue polling failing")
	}
}

func (p *Poller) markRecovered() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failing {
		p.failing = false
		log.WithFields(log.Fields{"cluster": p.cluster}).Info("job queue polling recovered")
	}
}

func (p *Poller) fetchJobInfos(ctx context.Context, ids []int) ([]JobInfo, error) {
	if len(ids) == 1 {
		info, err := FetchJobDetails(ctx, p.client, p.cluster, ids[0])
		if err != nil {
			return nil, err
		}
		return []JobInfo{info}, nil
	}
	// multiple new jobs: one bulk fetch
	infos, err := fetchJobsBulk(ctx, p.client, p.cluster, ids)
	if err == nil {
		return infos, nil
	}
	// fall back to individual fetches
	out := make([]JobInfo, 0, len(ids))
	for _, id := range ids {
		info, err := FetchJobDetails(ctx, p.client, p.cluster, id)
		if err != nil {
			return nil, err
		}
		out = append(out, info)
	}
	return out, nil
}
