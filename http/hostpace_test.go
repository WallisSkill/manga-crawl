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

type countingRT struct {
	calls  atomic.Int32
	status func(n int32) int
	times  []time.Time
}

func (c *countingRT) RoundTrip(r *http.Request) (*http.Response, error) {
	n := c.calls.Add(1)
	c.times = append(c.times, time.Now())
	return &http.Response{StatusCode: c.status(n), Body: io.NopCloser(strings.NewReader("ok")), Header: http.Header{}, Request: r}, nil
}

func withPace(t *testing.T, host string, p *hostPace, rt http.RoundTripper) {
	t.Helper()
	old := pacedHosts
	pacedHosts = map[string]*hostPace{host: p}
	SetRoundTripper(rt)
	t.Cleanup(func() { pacedHosts = old; SetRoundTripper(nil) })
}

func TestPaceForMatchesSubdomains(t *testing.T) {
	if paceFor("https://www.truyenqq.com.vn/x") == nil || paceFor("https://truyenqq.com.vn/x") == nil {
		t.Fatal("truyenqq not paced")
	}
	if paceFor("https://s11.cc3t.net/a.jpg") != nil || paceFor("https://nottruyenqq.com.vn/") != nil {
		t.Fatal("unrelated host paced")
	}
}

func TestPacedHostSpacesRequests(t *testing.T) {
	rt := &countingRT{status: func(int32) int { return 200 }}
	withPace(t, "paced.test", &hostPace{interval: 50 * time.Millisecond, rateLimitAttempts: 3, rateLimitDelay: 10 * time.Millisecond}, rt)
	for range 3 {
		if _, err := GetText(RequestParams{URL: "https://paced.test/a"}); err != nil {
			t.Fatal(err)
		}
	}
	if gap := rt.times[2].Sub(rt.times[0]); gap < 90*time.Millisecond {
		t.Fatalf("requests not spaced: %s", gap)
	}
}

func TestPacedHostWaitsOut429EvenWithoutRetry(t *testing.T) {
	rt := &countingRT{status: func(n int32) int {
		if n < 3 {
			return 429
		}
		return 200
	}}
	withPace(t, "paced.test", &hostPace{interval: time.Millisecond, rateLimitAttempts: 4, rateLimitDelay: 5 * time.Millisecond}, rt)
	if _, err := GetText(RequestParams{URL: "https://paced.test/a", DisableRetry: true}); err != nil {
		t.Fatal(err)
	}
	if rt.calls.Load() != 3 {
		t.Fatalf("calls = %d, want 3", rt.calls.Load())
	}
}

func TestPacedHostGivesUpAfterRateLimitAttempts(t *testing.T) {
	rt := &countingRT{status: func(int32) int { return 429 }}
	withPace(t, "paced.test", &hostPace{interval: time.Millisecond, rateLimitAttempts: 3, rateLimitDelay: time.Millisecond}, rt)
	if _, err := GetText(RequestParams{URL: "https://paced.test/a", DisableRetry: true}); err == nil {
		t.Fatal("want an error")
	}
	if rt.calls.Load() != 3 {
		t.Fatalf("calls = %d, want 3", rt.calls.Load())
	}
}
