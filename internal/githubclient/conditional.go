package githubclient

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"sync"
)

// maxCachedBody bounds one cached response so the cache cannot grow unbounded.
const maxCachedBody = 1 << 20

// CachedResponse is the validator and body of one previous GET response.
type CachedResponse struct {
	ETag string
	Link string
	Body []byte
}

// ResponseCache holds conditional-request state between collections. Updated
// returns only entries written during this collection.
type ResponseCache struct {
	mu      sync.Mutex
	entries map[string]CachedResponse
	updated map[string]CachedResponse
	touched map[string]struct{}
	hits    int
}

func NewResponseCache(entries map[string]CachedResponse) *ResponseCache {
	if entries == nil {
		entries = map[string]CachedResponse{}
	}
	return &ResponseCache{entries: entries, updated: map[string]CachedResponse{}, touched: map[string]struct{}{}}
}

// ResetSweep clears per-collection counters while retaining response validators.
func (c *ResponseCache) ResetSweep() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.updated = map[string]CachedResponse{}
	c.touched = map[string]struct{}{}
	c.hits = 0
}

// Updated returns new or refreshed entries to persist.
func (c *ResponseCache) Updated() map[string]CachedResponse {
	c.mu.Lock()
	defer c.mu.Unlock()
	result := make(map[string]CachedResponse, len(c.updated))
	for key, value := range c.updated {
		result[key] = value
	}
	return result
}

// Touched lists keys that were revalidated (304) and remain current.
func (c *ResponseCache) Touched() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	result := make([]string, 0, len(c.touched))
	for key := range c.touched {
		result = append(result, key)
	}
	return result
}

// Hits counts 304 responses served from the cache.
func (c *ResponseCache) Hits() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits
}

type conditionalTransport struct {
	next  http.RoundTripper
	cache *ResponseCache
}

func (t *conditionalTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet {
		return t.next.RoundTrip(req)
	}
	key := req.URL.String()
	t.cache.mu.Lock()
	cached, ok := t.cache.entries[key]
	t.cache.mu.Unlock()
	if ok {
		req = req.Clone(req.Context())
		req.Header.Set("If-None-Match", cached.ETag)
	}
	response, err := t.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if ok && response.StatusCode == http.StatusNotModified {
		_ = response.Body.Close()
		t.cache.mu.Lock()
		t.cache.hits++
		t.cache.touched[key] = struct{}{}
		t.cache.mu.Unlock()
		replay := *response
		replay.StatusCode = http.StatusOK
		replay.Status = "200 OK"
		replay.Header = response.Header.Clone()
		if cached.Link != "" {
			replay.Header.Set("Link", cached.Link)
		}
		replay.Header.Set("Content-Length", strconv.Itoa(len(cached.Body)))
		replay.ContentLength = int64(len(cached.Body))
		replay.Body = io.NopCloser(bytes.NewReader(cached.Body))
		return &replay, nil
	}
	etag := response.Header.Get("ETag")
	if response.StatusCode != http.StatusOK || etag == "" {
		return response, nil
	}
	original := response.Body
	body, err := io.ReadAll(io.LimitReader(original, maxCachedBody+1))
	if err != nil {
		_ = original.Close()
		return nil, err
	}
	if len(body) > maxCachedBody {
		// Oversized bodies stay uncached; replay what was read plus the remainder.
		response.Body = readCloser{io.MultiReader(bytes.NewReader(body), original), original}
		return response, nil
	}
	_ = original.Close()
	t.cache.mu.Lock()
	entry := CachedResponse{ETag: etag, Link: response.Header.Get("Link"), Body: body}
	t.cache.entries[key] = entry
	t.cache.updated[key] = entry
	t.cache.mu.Unlock()
	response.Body = io.NopCloser(bytes.NewReader(body))
	return response, nil
}

type readCloser struct {
	io.Reader
	io.Closer
}

// Transport wraps next with conditional requests backed by this cache.
func (c *ResponseCache) Transport(next http.RoundTripper) http.RoundTripper {
	return &conditionalTransport{next: next, cache: c}
}
