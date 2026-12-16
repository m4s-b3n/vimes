package githubclient

import (
	"errors"
	"net/http"
	"sync"
	"time"
)

var errRequestBudget = errors.New("GitHub request budget exhausted for this collection")
var errRateBackoff = errors.New("GitHub requested backoff; remaining requests deferred to the next collection")

type requestBudget struct {
	base http.RoundTripper
	mu   sync.Mutex
	left int
	used int
	stop bool
}

func (b *requestBudget) reset(limit int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.left = limit
	b.used = 0
	b.stop = false
}

func (b *requestBudget) RoundTrip(req *http.Request) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		if err := req.Context().Err(); err != nil {
			return nil, err
		}
		b.mu.Lock()
		if b.stop || b.left == 0 {
			err := errRequestBudget
			if b.stop {
				err = errRateBackoff
			}
			b.mu.Unlock()
			return nil, err
		}
		b.left--
		b.used++
		b.mu.Unlock()
		response, err := b.base.RoundTrip(req)
		if err != nil {
			return nil, err
		}
		if response.StatusCode == http.StatusTooManyRequests || response.Header.Get("X-RateLimit-Remaining") == "0" ||
			response.StatusCode == http.StatusForbidden && response.Header.Get("Retry-After") != "" {
			b.mu.Lock()
			b.stop = true
			b.mu.Unlock()
			return response, nil
		}
		if req.Method != http.MethodGet || attempt != 0 || response.StatusCode < 500 || response.Header.Get("Retry-After") != "" {
			return response, nil
		}
		_ = response.Body.Close()
		timer := time.NewTimer(time.Second)
		select {
		case <-timer.C:
		case <-req.Context().Done():
			timer.Stop()
			return nil, req.Context().Err()
		}
	}
}

func (c *Client) RequestsUsed() int {
	if c.budget == nil {
		return 0
	}
	c.budget.mu.Lock()
	defer c.budget.mu.Unlock()
	return c.budget.used
}
