// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package http

import (
	"net/url"
	"strings"
	"sync"
	"time"
)

// hostPace describes a site whose front rate-limits its HTML pages (not its
// image CDN): every request to it is spaced by interval, shared by every
// goroutine, and a 429 from it is waited out patiently instead of with the
// default short backoff.
type hostPace struct {
	interval time.Duration
	// rateLimitAttempts and rateLimitDelay replace maxAttempts and the
	// exponential backoff for this host's 429s, DisableRetry included
	// (identifying the site must not fail over a 429 either)
	rateLimitAttempts int
	rateLimitDelay    time.Duration

	// blockPath, when set, is a path the site redirects to instead of
	// answering a 429 when it wants a request to slow down (truyendich.fit
	// 307s an over-eager reader to /forbidden). Landing on it is treated as a
	// 429 so the same backoff-and-retry applies, rather than silently
	// following the redirect to an empty page and failing the chapter.
	blockPath string

	mu   sync.Mutex
	next time.Time
}

// pacedHosts are matched on the host and its subdomains.
//
// truyenqq.com.vn: its Cloudflare rule answers 429 (and then a "Just a
// moment" challenge for minutes) once a few reader pages are loaded in quick
// succession, and keeps answering 429 for several minutes after; one page
// every 5s got 8 of 8 answers once the block had lifted; faster paces
// weren't measured on an unblocked IP. Each chapter is one
// reader page, so the chapter concurrency alone trips it. The image CDN
// (cc3t.net) has no limit.
var pacedHosts = map[string]*hostPace{
	"truyenqq.com.vn": {interval: 5 * time.Second, rateLimitAttempts: 8, rateLimitDelay: 20 * time.Second},
	// every chapter is a page load; 12 of 12 answered at this pace
	// unmeasured: a polite pace for a library that serves one page per chapter
	"vietnamthuquan.eu":  {interval: time.Second, rateLimitAttempts: 8, rateLimitDelay: 20 * time.Second},
	// it 307s an over-eager reader to /forbidden (blockPath) rather than
	// answering 429; a 1s pace tripped it often enough that the 20s backoffs
	// made a run slow and jerky, so it's spaced at 5s to stay under the gate.
	"truyendich.fit":     {interval: 5 * time.Second, rateLimitAttempts: 8, rateLimitDelay: 20 * time.Second, blockPath: "/forbidden"},
	"metruyenchu.com.vn": {interval: time.Second, rateLimitAttempts: 8, rateLimitDelay: 20 * time.Second},
}

// paceFor returns the pace of the URL's host, or nil
func paceFor(rawURL string) *hostPace {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	for h, p := range pacedHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return p
		}
	}
	return nil
}

// wait blocks until this host's next request slot
func (p *hostPace) wait() {
	p.mu.Lock()
	now := time.Now()
	at := p.next
	if at.Before(now) {
		at = now
	}
	p.next = at.Add(p.interval)
	p.mu.Unlock()
	if d := time.Until(at); d > 0 {
		time.Sleep(d)
	}
}

// backoff pushes every pending request to this host back by d, so a 429
// pauses all of them, not only the one that got it
func (p *hostPace) backoff(d time.Duration) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if at := time.Now().Add(d); at.After(p.next) {
		p.next = at
		return true
	}
	return false
}

// hostOf returns the URL's host, for messages
func hostOf(rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil {
		return u.Hostname()
	}
	return rawURL
}
