//go:build mobile

package main

// The phone build. Wails has no phone support, so the same App is served over
// HTTP on the loopback interface and the phone's web view shows the same
// frontend: its bindings become POST /api/call (frontend/src/remote.ts) and its
// events a server-sent stream. The Android and iOS shells are in mobile/.
//
// Any app on the phone can reach a loopback port, so every request needs the
// cookie that the start URL's random token sets, and the port's own Host.

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"
)

const mobileCookie = "wis"

// mobileAddr keeps the same port from run to run: the page's storage, which holds
// the reading progress, belongs to the origin
const mobileAddr = "127.0.0.1:47321"

// mobileSink fans the App's events out to the connected pages
type mobileSink struct {
	mu      sync.Mutex
	clients map[chan []byte]bool
}

func sseEvent(event string, data any) []byte {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil
	}
	return fmt.Appendf(nil, "event: %s\ndata: %s\n\n", event, raw)
}

// Emit implements sink. A page that can't keep up is dropped: it connects
// again and gets a whole snapshot
func (s *mobileSink) Emit(event string, data any) {
	payload := sseEvent(event, data)
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.clients {
		select {
		case c <- payload:
		default:
			delete(s.clients, c)
			close(c)
		}
	}
}

// ChooseDirectory implements sink: the phone's folders are fixed
func (s *mobileSink) ChooseDirectory(_, _ string) (string, error) { return "", nil }

// Close implements sink
func (s *mobileSink) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.clients {
		delete(s.clients, c)
		close(c)
	}
}

func (s *mobileSink) add() chan []byte {
	c := make(chan []byte, 64)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clients[c] = true
	return c
}

func (s *mobileSink) remove(c chan []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.clients[c] {
		delete(s.clients, c)
		close(c)
	}
}

// mobileRefused are the bound methods that need a desktop
var mobileRefused = map[string]bool{"Update": true, "OpenFolder": true, "OpenSeriesFolder": true, "ChooseFolder": true, "ChooseLibraryFolder": true, "ShowBrowser": true}

type mobileServer struct {
	app    *App
	sink   *mobileSink
	token  string
	assets http.Handler
	index  []byte

	mu       sync.Mutex
	addr     string
	listener net.Listener
}

var errorType = reflect.TypeFor[error]()

// call runs a bound method with JSON arguments, as Wails does
func (m *mobileServer) call(name string, args []json.RawMessage) (any, error) {
	method := reflect.ValueOf(m.app).MethodByName(name)
	if !method.IsValid() || mobileRefused[name] {
		return nil, fmt.Errorf("%s isn't available on a phone", name)
	}
	t := method.Type()
	if t.NumIn() != len(args) {
		return nil, fmt.Errorf("%s takes %d arguments", name, t.NumIn())
	}
	in := make([]reflect.Value, len(args))
	for i, raw := range args {
		v := reflect.New(t.In(i))
		if err := json.Unmarshal(raw, v.Interface()); err != nil {
			return nil, err
		}
		in[i] = v.Elem()
	}
	var result any
	for _, out := range method.Call(in) {
		if out.Type() == errorType {
			if err, _ := out.Interface().(error); err != nil {
				return nil, err
			}
			continue
		}
		result = out.Interface()
	}
	return result, nil
}

func (m *mobileServer) allowed(r *http.Request) bool {
	c, err := r.Cookie(mobileCookie)
	return err == nil && subtle.ConstantTimeCompare([]byte(c.Value), []byte(m.token)) == 1
}

func (m *mobileServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	addr := m.addr
	m.mu.Unlock()
	if r.Host != addr {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.URL.Path == "/" && subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(m.token)) == 1 {
		http.SetCookie(w, &http.Cookie{Name: mobileCookie, Value: m.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if !m.allowed(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	switch r.URL.Path {
	case "/", "/index.html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(m.index)
	case "/api/call":
		m.serveCall(w, r)
	case "/api/events":
		m.serveEvents(w, r)
	case "/library/page", "/library/cover":
		m.app.lib.ServeHTTP(w, r)
	default:
		m.assets.ServeHTTP(w, r)
	}
}

func (m *mobileServer) serveCall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Method string            `json:"method"`
		Args   []json.RawMessage `json:"args"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&req) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	res := map[string]any{}
	if result, err := m.call(req.Method, req.Args); err != nil {
		res["error"] = windowError(err)
	} else {
		res["result"] = result
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func (m *mobileServer) serveEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	c := m.sink.add()
	defer m.sink.remove(c)
	// a page that connects again has missed events, so it starts from a snapshot
	for _, e := range [][]byte{sseEvent("chapters", m.app.Chapters()), sseEvent("state", m.app.State()), sseEvent("selection", m.app.Selection()), sseEvent("log", m.app.Log())} {
		w.Write(e)
	}
	flusher.Flush()
	beat := time.NewTicker(20 * time.Second)
	defer beat.Stop()
	for {
		select {
		case payload, open := <-c:
			if !open {
				return
			}
			if _, err := w.Write(payload); err != nil {
				return
			}
		case <-beat.C:
			if _, err := w.Write([]byte(": beat\n\n")); err != nil {
				return
			}
		case <-r.Context().Done():
			return
		}
		flusher.Flush()
	}
}

func (m *mobileServer) listen(addr string) error {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.listener, m.addr = l, l.Addr().String()
	m.mu.Unlock()
	go http.Serve(l, m)
	return nil
}

// resume listens again on the same port when the system took the socket away
// while the app was suspended, as iOS does
func (m *mobileServer) resume() {
	m.mu.Lock()
	addr, old := m.addr, m.listener
	m.mu.Unlock()
	if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		c.Close()
		return
	}
	old.Close()
	_ = m.listen(addr)
}

var (
	mobileOnce sync.Once
	mobile     *mobileServer
	mobileURL  string
)

// startMobile starts the server once and returns the URL the web view opens,
// "" when it couldn't. dataDir holds the settings, downloads the series.
func startMobile(dataDir, downloads, addr string) string {
	mobileOnce.Do(func() {
		// Go finds the user's folders through these, which a phone doesn't set
		for name, dir := range map[string]string{"HOME": dataDir, "XDG_CONFIG_HOME": filepath.Join(dataDir, "config"), "XDG_CACHE_HOME": filepath.Join(dataDir, "cache"), "TMPDIR": filepath.Join(dataDir, "tmp")} {
			os.MkdirAll(dir, 0o700)
			os.Setenv(name, dir)
		}
		os.MkdirAll(downloads, 0o755)

		secret := make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return
		}
		dist, err := fs.Sub(assets, "frontend/dist")
		if err != nil {
			return
		}
		index, err := fs.ReadFile(dist, "index.html")
		if err != nil {
			return
		}
		index = bytes.Replace(index, []byte("<head>"), []byte("<head><script>window.wisRemote=true</script>"), 1)

		sink := &mobileSink{clients: map[chan []byte]bool{}}
		var app *App
		ctrl, prefsPath := newSession(func() {
			if app != nil {
				app.notify()
			}
		})
		app = newApp(ctrl, sink, prefsPath, "", versionString())
		app.installed = false
		o := optionsOf(ctrl.Settings())
		o.OutputDir, o.SeriesFolder = downloads, true
		_ = app.SetOptions(o)
		ctrl.SetPrefs(func(p *PrefsDTO) { p.LibraryDir = downloads })
		app.launch()

		m := &mobileServer{app: app, sink: sink, token: hex.EncodeToString(secret), assets: http.FileServerFS(dist), index: index}
		// a taken port costs the reading progress of this run, not the app
		if m.listen(addr) != nil && m.listen("127.0.0.1:0") != nil {
			return
		}
		mobile, mobileURL = m, "http://"+m.addr+"/?t="+m.token
	})
	return mobileURL
}

func resumeMobile() {
	if mobile != nil {
		mobile.resume()
	}
}
