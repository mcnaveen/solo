package solo

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

const (
	livePath  = "/_solo/live"
	maxTopics = 20
)

// hub sends the names of topics to the open pages.
type hub struct {
	mu     sync.Mutex
	topics map[string]map[chan struct{}]bool
	done   chan struct{}
	once   sync.Once
}

func newHub() *hub {
	return &hub{topics: map[string]map[chan struct{}]bool{}, done: make(chan struct{})}
}

func (h *hub) close() { h.once.Do(func() { close(h.done) }) }

// Publish tells the pages with useLive(topic) to load their data again. It sends no data, only
// this signal, so each visitor gets only what the loader gives. It does not wait. It reaches
// only the visitors of this program, and not those of a second copy on another server.
func (a *App) Publish(topic string) {
	a.hub.mu.Lock()
	defer a.hub.mu.Unlock()
	for c := range a.hub.topics[topic] {
		select {
		case c <- struct{}{}:
		default: // a signal waits already
		}
	}
}

func (h *hub) join(topics []string, c chan struct{}) (leave func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, t := range topics {
		if h.topics[t] == nil {
			h.topics[t] = map[chan struct{}]bool{}
		}
		h.topics[t][c] = true
	}
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, t := range topics {
			delete(h.topics[t], c)
			if len(h.topics[t]) == 0 {
				delete(h.topics, t)
			}
		}
	}
}

func (h *hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	topics := r.URL.Query()["topic"]
	if len(topics) == 0 || len(topics) > maxTopics {
		http.Error(w, fmt.Sprintf("Give 1 to %d topics.", maxTopics), http.StatusBadRequest)
		return
	}
	signal := make(chan struct{}, 1)
	defer h.join(topics, signal)()
	out := http.NewResponseController(w)
	out.SetWriteDeadline(time.Time{}) // this response has no end
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") // for nginx
	send := func(text string) bool {
		_, err := w.Write([]byte(text))
		return err == nil && out.Flush() == nil
	}
	beat := time.NewTicker(25 * time.Second) // proxies close a silent connection
	defer beat.Stop()
	for ok := send("retry: 1000\n\n"); ok; {
		select {
		case <-r.Context().Done():
			return
		case <-h.done:
			return
		case <-signal:
			ok = send("data: refresh\n\n")
		case <-beat.C:
			ok = send(": still here\n\n")
		}
	}
}
