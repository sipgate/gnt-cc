package jobs

import (
	"sync"
	"time"
)

// Hub owns one Poller per cluster and fans events out to subscribers.
// Frontend SSE sessions subscribe via the hub; the poller for a cluster
// only runs while at least one subscriber exists.
type Hub struct {
	client       RAPIReader
	pollInterval time.Duration

	mu         sync.Mutex
	pollers    map[string]*Poller
	listeners  map[chan Event]map[string]struct{} // listener -> subscribed clusters
}

func NewHub(client RAPIReader, pollInterval time.Duration) *Hub {
	if pollInterval <= 0 {
		pollInterval = 2 * time.Second
	}
	return &Hub{
		client:       client,
		pollInterval: pollInterval,
		pollers:      make(map[string]*Poller),
		listeners:    make(map[chan Event]map[string]struct{}),
	}
}

// Subscribe registers a listener for events of the given clusters and
// returns the event channel. The pollers for those clusters are started
// (refcounted) as needed.
func (h *Hub) Subscribe(clusters []string) chan Event {
	ch := make(chan Event, 64)

	h.mu.Lock()
	h.listeners[ch] = make(map[string]struct{})
	for _, cluster := range clusters {
		h.listeners[ch][cluster] = struct{}{}
		poller, ok := h.pollers[cluster]
		if !ok {
			poller = NewPoller(cluster, h.client, h.broadcast, h.pollInterval)
			h.pollers[cluster] = poller
		}
		poller.Acquire()
	}
	h.mu.Unlock()

	return ch
}

// Unsubscribe removes a listener. When the last listener for a cluster
// goes away, that cluster's poller is stopped (RAPI load back to zero).
func (h *Hub) Unsubscribe(ch chan Event) {
	h.mu.Lock()
	clusters, ok := h.listeners[ch]
	if !ok {
		h.mu.Unlock()
		return
	}
	delete(h.listeners, ch)
	pollers := make([]*Poller, 0, len(clusters))
	for cluster := range clusters {
		if poller, ok := h.pollers[cluster]; ok {
			pollers = append(pollers, poller)
		}
	}
	h.mu.Unlock()

	for _, poller := range pollers {
		poller.Release()
	}
}

// broadcast delivers an event to all listeners subscribed to its
// cluster. Never blocks: a full listener channel means the SSE
// connection is gone or slow and the event is dropped for it.
func (h *Hub) broadcast(event Event) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for ch, clusters := range h.listeners {
		if _, subscribed := clusters[event.Cluster]; !subscribed {
			continue
		}
		select {
		case ch <- event:
		default:
		}
	}
}
