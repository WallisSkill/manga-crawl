// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package http

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// redirectRT answers a 307 to blockPath for the first blocks calls, then 200.
type redirectRT struct {
	calls     atomic.Int32
	blocks    int32
	blockPath string
}

func (c *redirectRT) RoundTrip(r *http.Request) (*http.Response, error) {
	n := c.calls.Add(1)
	if n <= c.blocks {
		h := http.Header{}
		h.Set("Location", c.blockPath)
		return &http.Response{StatusCode: http.StatusTemporaryRedirect, Body: io.NopCloser(strings.NewReader("")), Header: h, Request: r}, nil
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok")), Header: http.Header{}, Request: r}, nil
}

// A redirect to the host's blockPath is treated as a 429: the pace backs off
// and retries instead of silently following it to an empty page.
func TestBlockPathRedirectRetriesLikeRateLimit(t *testing.T) {
	rt := &redirectRT{blocks: 2, blockPath: "/forbidden"}
	withPace(t, "paced.test", &hostPace{interval: time.Millisecond, rateLimitAttempts: 5, rateLimitDelay: 2 * time.Millisecond, blockPath: "/forbidden"}, rt)
	body, err := GetText(RequestParams{URL: "https://paced.test/doc-truyen/x/chuong-1"})
	if err != nil {
		t.Fatalf("want success after backoff, got %v", err)
	}
	if body != "ok" {
		t.Fatalf("body = %q, want ok", body)
	}
	// two blocked redirects + one that goes through
	if rt.calls.Load() != 3 {
		t.Fatalf("calls = %d, want 3", rt.calls.Load())
	}
}

// A host that never stops blocking gives up after rateLimitAttempts rather
// than following the redirect to a 200 forbidden page.
func TestBlockPathRedirectGivesUp(t *testing.T) {
	rt := &redirectRT{blocks: 1000, blockPath: "/forbidden"}
	withPace(t, "paced.test", &hostPace{interval: time.Millisecond, rateLimitAttempts: 3, rateLimitDelay: time.Millisecond, blockPath: "/forbidden"}, rt)
	if _, err := GetText(RequestParams{URL: "https://paced.test/doc-truyen/x/chuong-1", DisableRetry: true}); err == nil {
		t.Fatal("want an error")
	}
	if rt.calls.Load() != 3 {
		t.Fatalf("calls = %d, want 3", rt.calls.Load())
	}
}
