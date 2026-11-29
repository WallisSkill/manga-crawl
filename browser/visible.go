// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package browser

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	cdpbrowser "github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

var (
	// hostsMu guards required, needed and restart
	hostsMu sync.Mutex
	// required holds the hosts grabbers declared never pass a headless
	// browser (RequireVisible)
	required = map[string]bool{}
	// needed holds the hosts that escalated to a visible window, for the
	// rest of the process: closing the browser doesn't make them pass
	// headless any better
	needed = map[string]bool{}
	// restart holds the hosts declared with RestartOnRateLimit
	restart = map[string]bool{}
	// restartPages holds the pages declared with RestartOnPage, by host
	restartPages = map[string]restartPage{}
	// hidden holds the hosts declared with OffscreenWindow
	hidden = map[string]bool{}
)

// OffscreenWindow declares that host (and its subdomains) fails a headless
// browser's check (e.g. a Turnstile it never passes) but needs no user: its
// pages load in a real browser window kept off the screen, so nothing pops up.
// The user's choice of a visible browser (SetVisible) shows it on screen.
func OffscreenWindow(host string) {
	hostsMu.Lock()
	defer hostsMu.Unlock()
	hidden[normalHost(host)] = true
}

// offscreenWindow reports whether host was declared with OffscreenWindow
func offscreenWindow(host string) bool {
	hostsMu.Lock()
	defer hostsMu.Unlock()
	return matchHost(hidden, normalHost(host))
}

// restartPage is a host's RestartOnPage declaration
type restartPage struct {
	paths []string
	delay time.Duration
}

// RestartOnPage declares that when host (or a subdomain) sends the browser to
// a page whose path starts with one of paths (a rate limiter's "slow down"
// page, such as /cooldown), the load is dropped at once: the browser is closed,
// and after delay the page is tried again in a new one.
func RestartOnPage(host string, delay time.Duration, paths ...string) {
	hostsMu.Lock()
	defer hostsMu.Unlock()
	restartPages[normalHost(host)] = restartPage{paths: paths, delay: delay}
}

// restartPageOf reports whether rawURL is a page declared with RestartOnPage,
// and the delay before trying again
func restartPageOf(rawURL string) (time.Duration, bool) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0, false
	}
	host := normalHost(u.Hostname())
	hostsMu.Lock()
	defer hostsMu.Unlock()
	for h, p := range restartPages {
		if host != h && !strings.HasSuffix(host, "."+h) {
			continue
		}
		for _, path := range p.paths {
			if strings.HasPrefix(u.Path, path) {
				return p.delay, true
			}
		}
	}
	return 0, false
}

// RequireVisible declares that host (and its subdomains) never passes a
// headless browser, e.g. it serves a captcha of its own to it, so its pages
// start in a visible window right away instead of after a wasted headless
// probe. Grabbers call it from an init function.
func RequireVisible(host string) {
	hostsMu.Lock()
	defer hostsMu.Unlock()
	required[normalHost(host)] = true
}

// RestartOnRateLimit declares that host (and its subdomains) rate-limits per
// browser session: 429/5xx pages are retried in a fresh browser, which drops
// the cookies. Declare it only where waiting in the same browser fails.
func RestartOnRateLimit(host string) {
	hostsMu.Lock()
	defer hostsMu.Unlock()
	restart[normalHost(host)] = true
}

// restartsOnRateLimit reports whether host was declared with RestartOnRateLimit
func restartsOnRateLimit(host string) bool {
	hostsMu.Lock()
	defer hostsMu.Unlock()
	return matchHost(restart, normalHost(host))
}

// NeedsVisible reports whether pages of rawURL's site (a URL or a bare host)
// start in a visible window on their own: the site was declared with
// RequireVisible, or it needed the escalation earlier in this process.
func NeedsVisible(rawURL string) bool {
	host := normalHost(hostOf(rawURL))
	if host == "" {
		return false
	}
	hostsMu.Lock()
	defer hostsMu.Unlock()
	return matchHost(required, host) || matchHost(needed, host)
}

// rememberVisible records that host needed a visible window. It returns a
// func that forgets it again, for a visible start that failed.
func rememberVisible(host string) (forget func()) {
	host = normalHost(host)
	hostsMu.Lock()
	defer hostsMu.Unlock()
	if needed[host] {
		return func() {}
	}
	needed[host] = true
	return func() {
		hostsMu.Lock()
		defer hostsMu.Unlock()
		delete(needed, host)
	}
}

// normalHost lowercases host and drops a www. prefix
func normalHost(host string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(host)), "www.")
}

// matchHost reports whether host, or a domain it's under, is in set
func matchHost(set map[string]bool, host string) bool {
	for h := range set {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// Attention is reported when a visible browser window may need the user (a
// check or captcha to solve there), and again with Active unset once it no
// longer does: the page rendered, or its load ended.
type Attention struct {
	Active bool
	// Host is the site the page is from
	Host string
	// Browser is the browser's name ("Brave"), "" when unknown
	Browser string
}

// Message is the text shown to the user for an active Attention
func (a Attention) Message() string {
	who := "A browser window opened"
	if a.Browser != "" {
		who = a.Browser + " opened a window"
	}
	return fmt.Sprintf("%s to pass a check on %s. There may be a captcha or puzzle to solve there; the download continues by itself once it's done.", who, a.Host)
}

var (
	attentionMu sync.Mutex
	attentionFn func(Attention)
)

// SetAttentionHandler sets the function told about Attention changes, nil for
// none. It's called from the goroutine loading the page, and must not call
// back into the package's page loads.
func SetAttentionHandler(fn func(Attention)) {
	attentionMu.Lock()
	defer attentionMu.Unlock()
	attentionFn = fn
}

// alert is the Attention of one page load: raised at most once, and ended
// once, after which raising it does nothing
type alert struct {
	mu     sync.Mutex
	a      Attention
	front  func()
	raised bool
	ended  bool
}

// raise reports the attention and brings the window to the front, unless
// it was already raised or the load is over
func (al *alert) raise() {
	al.mu.Lock()
	defer al.mu.Unlock()
	if al.raised || al.ended {
		return
	}
	al.raised = true
	if al.front != nil {
		go al.front()
	}
	report(Attention{Active: true, Host: al.a.Host, Browser: al.a.Browser})
}

// end reports the attention is over, if it was raised
func (al *alert) end() {
	al.mu.Lock()
	defer al.mu.Unlock()
	if al.ended {
		return
	}
	al.ended = true
	if al.raised {
		report(Attention{Host: al.a.Host, Browser: al.a.Browser})
	}
}

func report(a Attention) {
	attentionMu.Lock()
	fn := attentionFn
	attentionMu.Unlock()
	if fn != nil {
		fn(a)
	}
}

// BringToFront brings the visible browser window to the front, if one is
// open. Best effort: some systems (Windows) may refuse to steal the focus.
func BringToFront() {
	if i := current.Load(); i != nil && i.headed && i.front != nil {
		i.front()
	}
}

// bringToFront restores the window of the tab in ctx and raises it
func bringToFront(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_ = chromedp.Do(ctx, chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		// a minimized window has to be restored before it can come forward
		if win, err := cdp.Call(ctx, t, cdpbrowser.GetWindowForTarget, cdpbrowser.GetWindowForTargetParams{}); err == nil && needsRestore(win.Bounds) {
			_, _ = cdp.Call(ctx, t, cdpbrowser.SetWindowBounds, cdpbrowser.SetWindowBoundsParams{WindowID: win.WindowID, Bounds: &cdpbrowser.Bounds{WindowState: cdpbrowser.WindowStateNormal}})
		}
		_, err := cdp.Call(ctx, t, page.BringToFront, cdp.Empty{})
		return err
	}))
}

// needsRestore reports whether a window must be restored to come forward:
// only a minimized one, so a maximized or fullscreen window stays as it is
func needsRestore(b *cdpbrowser.Bounds) bool {
	return b != nil && b.WindowState == cdpbrowser.WindowStateMinimized
}

// browserName is the name users know the browser at execPath by, "" when
// it isn't one of the usual ones
func browserName(execPath string) string {
	full := strings.ToLower(strings.ReplaceAll(execPath, `\`, "/"))
	base := strings.TrimSuffix(filepath.Base(full), ".exe")
	switch {
	case strings.Contains(base, "brave"):
		return "Brave"
	case strings.Contains(base, "msedge"), strings.Contains(base, "edge"):
		return "Microsoft Edge"
	// Chromium's Windows build is a chrome.exe too
	case strings.Contains(full, "chromium"):
		return "Chromium"
	case strings.Contains(base, "chrome") && !strings.Contains(base, "headless"):
		return "Google Chrome"
	}
	return ""
}
