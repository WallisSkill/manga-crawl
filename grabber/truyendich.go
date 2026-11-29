// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/browser"
	"github.com/elboletaire/manga-downloader/http"
)

// TruyenDich is a grabber for truyendich.fit (Vietnamese web novels, machine
// translated): chapters are text. A series' page links its first and latest
// chapters, /doc-truyen/{slug}/chuong-N. Some of its translations come with the
// words broken up by spaces, which novelParagraphs puts back together.
type TruyenDich struct {
	*Grabber
	once  sync.Once
	err   error
	title string
	cover string
	count int
}

// TruyenDichChapter represents a TruyenDich chapter
type TruyenDichChapter struct {
	Chapter
}

var (
	truyenDichPathRe    = regexp.MustCompile(`^/doc-truyen/([^/]+)`)
	truyenDichChapterRe = regexp.MustCompile(`/chuong-(\d+)/?$`)
	truyenDichCountRe   = regexp.MustCompile(`Số chương\s*(\d{1,3}(?:[.,]\d{3})*)`)
)

// truyenDichBase is the site's origin; a var for the tests
var truyenDichBase = "https://truyendich.fit"

// truyenDichContentSelector holds a chapter's text; the browser waits for it
// and novelParagraphs reads from it
const truyenDichContentSelector = "#original-content-tab"

// truyenDichRender renders a chapter page in a browser and returns its HTML; a
// var so the test can serve stub HTML without a browser
var truyenDichRender = browser.GetHTML

// truyenDichTimeout bounds a chapter render
const truyenDichTimeout = 60 * time.Second

// truyenDichCooldownDelay is the wait before a chapter sent to the site's
// /cooldown ("đi quá nhanh") page is tried again. Its countdown is per browser
// session, so instead of waiting it out the browser is closed and the chapter
// retried in a new one.
const truyenDichCooldownDelay = time.Second

// The site fails a headless browser's Turnstile, so it loads in a real window
// kept off the screen (nothing pops up), and its /cooldown page restarts the
// browser.
func init() {
	browser.OffscreenWindow("truyendich.fit")
	browser.RestartOnPage("truyendich.fit", truyenDichCooldownDelay, "/cooldown")
}

// truyenDich chapters are spaced by this interval, shared across the download's
// goroutines, so a run stays under the /cooldown rate trigger. When one still
// fires, the chapter is retried in a new browser (RestartOnPage).
var (
	truyenDichInterval = 4 * time.Second
	truyenDichMu       sync.Mutex
	truyenDichNext     time.Time
)

// truyenDichPace blocks until this host's next render slot
func truyenDichPace() {
	truyenDichMu.Lock()
	now := time.Now()
	at := truyenDichNext
	if at.Before(now) {
		at = now
	}
	truyenDichNext = at.Add(truyenDichInterval)
	truyenDichMu.Unlock()
	if d := time.Until(at); d > 0 {
		time.Sleep(d)
	}
}

func NewTruyenDich(g *Grabber) *TruyenDich {
	return &TruyenDich{Grabber: g}
}

// Test returns true for a series' or a chapter's URL on truyendich.fit
func (d *TruyenDich) Test() (bool, error) {
	u, err := url.Parse(d.URL)
	if err != nil {
		return false, err
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	return host == "truyendich.fit" && truyenDichPathRe.MatchString(u.Path), nil
}

// GetFormat returns "txt" for raw output and "epub" for any other
func (d *TruyenDich) GetFormat() string {
	if d.Settings.Format == "raw" {
		return "txt"
	}
	return "epub"
}

// GetReadingDirection is always left to right for Vietnamese text
func (d *TruyenDich) GetReadingDirection() string { return "ltr" }

func (d *TruyenDich) seriesURL() string {
	u, err := url.Parse(d.URL)
	if err != nil {
		return ""
	}
	match := truyenDichPathRe.FindStringSubmatch(u.Path)
	if match == nil {
		return ""
	}
	return truyenDichBase + "/doc-truyen/" + match[1]
}

// SourceURL is the series' page, whatever page the site was opened with
func (d *TruyenDich) SourceURL() string { return d.seriesURL() }

func (d *TruyenDich) load() error {
	d.once.Do(func() { d.err = d.fetchSeries() })
	return d.err
}

func (d *TruyenDich) fetchSeries() error {
	series := d.seriesURL()
	if series == "" {
		return errSeriesNotFound(d.URL)
	}
	body, err := http.GetText(http.RequestParams{URL: series})
	if err != nil {
		return err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return err
	}
	d.title = sanitizeTitle(doc.Find("h1").First().Text())
	if d.title == "" {
		return errSeriesNotFound(d.URL)
	}
	d.cover = absoluteURL(series, doc.Find(`meta[property="og:image"]`).AttrOr("content", ""))
	if match := truyenDichCountRe.FindStringSubmatch(doc.Text()); match != nil {
		d.count, _ = strconv.Atoi(strings.NewReplacer(",", "", ".", "").Replace(match[1]))
	}
	doc.Find(`a[href*="/chuong-"]`).Each(func(_ int, s *goquery.Selection) {
		if match := truyenDichChapterRe.FindStringSubmatch(s.AttrOr("href", "")); match != nil {
			n, _ := strconv.Atoi(match[1])
			d.count = max(d.count, n)
		}
	})
	if d.count == 0 {
		return errSeriesNotFound(d.URL)
	}
	return nil
}

// FetchTitle returns the series' title
func (d *TruyenDich) FetchTitle() (string, error) {
	err := d.load()
	return d.title, err
}

// CoverURL returns the series' cover
func (d *TruyenDich) CoverURL() string {
	_ = d.load()
	return d.cover
}

// FetchChapters lists the series' chapters, by number
func (d *TruyenDich) FetchChapters() (chapters Filterables, errs []error) {
	if err := d.load(); err != nil {
		return nil, []error{err}
	}
	for n := 1; n <= d.count; n++ {
		chapters = append(chapters, &TruyenDichChapter{Chapter{
			Number: float64(n),
			Title:  NumberLabel(float64(n)),
			ID:     strconv.Itoa(n),
		}})
	}
	return chapters, nil
}

// FetchChapter returns the chapter's text
func (d *TruyenDich) FetchChapter(f Filterable) (*Chapter, error) {
	n := strconv.Itoa(int(f.GetNumber()))
	series := d.seriesURL()
	// The site's Cloudflare front serves chapter pages only to a real browser
	// (a plain HTTP client is sent to /forbidden), so render the chapter in one
	// and read the text from the DOM once #original-content-tab is in. GetHTML
	// runs in a window kept off the screen (see init). Pace the renders; a
	// /cooldown page restarts the browser and retries.
	truyenDichPace()
	body, err := truyenDichRender(series+"/chuong-"+n, truyenDichContentSelector, truyenDichTimeout)
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	text, err := novelParagraphs(doc.Find(truyenDichContentSelector).First())
	if err != nil {
		return nil, err
	}
	heading := "Chương " + n
	if name := JoinSplitVietnamese(sanitizeTitle(doc.Find("h1").First().Text())); name != "" {
		heading += ": " + name
	}
	return &Chapter{
		Number:     f.GetNumber(),
		Title:      f.GetTitle(),
		ID:         n,
		Text:       text,
		TextTitle:  heading,
		PagesCount: 1,
		Pages:      []Page{{Number: 1}},
	}, nil
}
