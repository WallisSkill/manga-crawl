// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// MeTruyenChu is a grabber for metruyenchu.com.vn (Vietnamese web novels):
// chapters are text (Chapter.Text), not images. Its chapter list endpoint
// (/get/listchap) answers 500, in a browser too, and chapter URLs end in a
// random id, so the series page only gives the first and the latest chapters.
// The listing is every number between them, and FetchChapter walks the
// readers' previous/next links to the one asked for, from the closest URL it
// knows. The URLs it meets are kept on disk, so a later run starts from them.
type MeTruyenChu struct {
	*Grabber
	once  sync.Once
	err   error
	title string
	cover string
	first int
	last  int

	// mu makes the walk one request at a time, whatever the concurrency
	mu    sync.Mutex
	urls  map[int]string
	texts map[int]novelText
}

type novelText struct{ title, text string }

// MeTruyenChuChapter represents a MeTruyenChu chapter
type MeTruyenChuChapter struct {
	Chapter
}

var (
	meTruyenChuChapterRe = regexp.MustCompile(`^/([^/]+)/chuong-0*(\d+)-[^/]+/?$`)
	meTruyenChuPrevRe    = regexp.MustCompile(`var prevChap = '([^']*)'`)
	meTruyenChuNextRe    = regexp.MustCompile(`var nextChap = '([^']*)'`)
)

// meTruyenChuBase is the site's origin; a var for the tests
var meTruyenChuBase = "https://metruyenchu.com.vn"

func NewMeTruyenChu(g *Grabber) *MeTruyenChu {
	return &MeTruyenChu{Grabber: g, urls: map[int]string{}, texts: map[int]novelText{}}
}

// Test returns true if the URL is a metruyenchu.com.vn URL
func (m *MeTruyenChu) Test() (bool, error) {
	u, err := url.Parse(m.URL)
	if err != nil {
		return false, err
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	return host == "metruyenchu.com.vn" || host == "metruyenchuvn.com", nil
}

// GetFormat returns "txt" for raw output and "epub" for any other: text has no
// pages for a comic archive to hold
func (m *MeTruyenChu) GetFormat() string {
	if m.Settings.Format == "raw" {
		return "txt"
	}
	return "epub"
}

// GetReadingDirection is always left to right for Vietnamese text
func (m *MeTruyenChu) GetReadingDirection() string { return "ltr" }

// meTruyenChuSlug returns the series' slug of a series or chapter URL
func meTruyenChuSlug(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.Split(strings.Trim(u.Path, "/"), "/")[0]
}

// learn records a chapter link of the series, and returns its number and path
func (m *MeTruyenChu) learn(slug, href string) (int, string, bool) {
	u, err := url.Parse(href)
	if err != nil {
		return 0, "", false
	}
	match := meTruyenChuChapterRe.FindStringSubmatch(u.Path)
	if match == nil || match[1] != slug {
		return 0, "", false
	}
	n, err := strconv.Atoi(match[2])
	if err != nil {
		return 0, "", false
	}
	if _, known := m.urls[n]; !known {
		m.urls[n] = u.Path
	}
	return n, u.Path, true
}

// load reads the series page, once
func (m *MeTruyenChu) load() error {
	m.once.Do(func() { m.err = m.fetchSeries() })
	return m.err
}

func (m *MeTruyenChu) fetchSeries() error {
	slug := meTruyenChuSlug(m.URL)
	if slug == "" {
		return errSeriesNotFound(m.URL)
	}
	body, err := http.GetText(http.RequestParams{URL: meTruyenChuBase + "/" + slug})
	if err != nil {
		return err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return err
	}
	m.title = sanitizeTitle(doc.Find(`h1[itemprop="name"]`).First().Text())
	m.cover = absoluteURL(meTruyenChuBase, doc.Find(`img[itemprop="image"]`).First().AttrOr("src", ""))
	m.mu.Lock()
	defer m.mu.Unlock()
	listed := false
	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		n, _, ok := m.learn(slug, s.AttrOr("href", ""))
		if !ok {
			return
		}
		if !listed {
			m.first, m.last, listed = n, n, true
		}
		m.first, m.last = min(m.first, n), max(m.last, n)
	})
	if m.title == "" || !listed {
		return errSeriesNotFound(m.URL)
	}
	m.learn(slug, m.URL)
	for n, path := range m.readCache(slug) {
		if _, known := m.urls[n]; !known && n >= m.first && n <= m.last {
			m.urls[n] = path
		}
	}
	return nil
}

// FetchTitle returns the series title
func (m *MeTruyenChu) FetchTitle() (string, error) {
	err := m.load()
	return m.title, err
}

// CoverURL returns the series' cover
func (m *MeTruyenChu) CoverURL() string {
	_ = m.load()
	return m.cover
}

// FetchChapters lists every number between the first and the latest chapters
func (m *MeTruyenChu) FetchChapters() (chapters Filterables, errs []error) {
	if err := m.load(); err != nil {
		return nil, []error{err}
	}
	for n := m.first; n <= m.last; n++ {
		chapters = append(chapters, &MeTruyenChuChapter{Chapter{
			Number: float64(n),
			Title:  NumberLabel(float64(n)),
			ID:     strconv.Itoa(n),
		}})
	}
	return chapters, nil
}

// FetchChapter walks to the chapter and returns its text
func (m *MeTruyenChu) FetchChapter(f Filterable) (*Chapter, error) {
	if err := m.load(); err != nil {
		return nil, err
	}
	want := int(f.GetNumber())
	m.mu.Lock()
	defer m.mu.Unlock()
	text, ok := m.texts[want]
	if !ok {
		var err error
		if text, err = m.walk(want); err != nil {
			return nil, err
		}
	}
	return &Chapter{
		Number:     f.GetNumber(),
		Title:      f.GetTitle(),
		ID:         strconv.Itoa(want),
		Text:       text.text,
		TextTitle:  text.title,
		PagesCount: 1,
		// stands for the text, so progress counts the chapter as one page
		Pages: []Page{{Number: 1}},
	}, nil
}

func distance(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

// closest returns the known chapter nearest to want
func (m *MeTruyenChu) closest(want int) int {
	best, found := 0, false
	for n := range m.urls {
		d, b := distance(n, want), distance(best, want)
		if !found || d < b || (d == b && n < best) {
			best, found = n, true
		}
	}
	return best
}

// walk follows the readers' links from the closest known chapter to want. The
// texts it passes are kept, as a run usually asks for them too
func (m *MeTruyenChu) walk(want int) (novelText, error) {
	slug := meTruyenChuSlug(m.URL)
	defer m.writeCache(slug)
	at := m.closest(want)
	forward := at <= want
	path := m.urls[at]
	// numbers can repeat or skip, so the steps are bounded rather than counted
	for steps := 2*distance(want, at) + 10; steps > 0; steps-- {
		body, err := http.GetText(http.RequestParams{URL: meTruyenChuBase + path, Referer: meTruyenChuBase + "/" + slug})
		if err != nil {
			return novelText{}, err
		}
		text, err := parseNovelText(body)
		if err != nil {
			return novelText{}, fmt.Errorf("chapter %d: %w", at, err)
		}
		if _, seen := m.texts[at]; !seen {
			m.texts[at] = text
		}
		if at == want {
			return m.texts[at], nil
		}
		re := meTruyenChuPrevRe
		if forward {
			re = meTruyenChuNextRe
		}
		link := re.FindStringSubmatch(body)
		if link == nil {
			break
		}
		n, next, ok := m.learn(slug, link[1])
		if !ok || (forward && n > want) || (!forward && n < want) {
			break
		}
		at, path = n, next
	}
	return novelText{}, fmt.Errorf("the site has no chapter %d", want)
}

var novelBlankRe = regexp.MustCompile(`[ \t\x{00a0}]+`)

// parseNovelText reads a reader page: its heading and its text
func parseNovelText(body string) (novelText, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return novelText{}, err
	}
	text, err := novelParagraphs(doc.Find("#vungdoc .truyen").First())
	if err != nil {
		return novelText{}, err
	}
	return novelText{title: sanitizeTitle(doc.Find(".current-chapter").First().Text()), text: text}, nil
}

// novelParagraphs reads the element holding a novel's text as plain paragraphs
// separated by a blank line
func novelParagraphs(content *goquery.Selection) (string, error) {
	content.Find("script, style, iframe, ins, a, img, button").Remove()
	content.Find("br").ReplaceWithHtml("\n")
	content.Find("p, div").Each(func(_ int, s *goquery.Selection) { s.AppendHtml("\n") })
	var paragraphs []string
	for _, line := range strings.Split(content.Text(), "\n") {
		if line = strings.TrimSpace(novelBlankRe.ReplaceAllString(line, " ")); line != "" {
			paragraphs = append(paragraphs, JoinSplitVietnamese(line))
		}
	}
	if len(paragraphs) == 0 {
		return "", errors.New("no text found")
	}
	return strings.Join(paragraphs, "\n\n"), nil
}

// meTruyenChuCacheDir is where the chapter URLs are kept; a var for the tests
var meTruyenChuCacheDir = func() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "manga-downloader", "metruyenchu")
}

// cacheFile names the series' file by a hash, as the slug comes from the URL
func (m *MeTruyenChu) cacheFile(slug string) string {
	dir := meTruyenChuCacheDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, fmt.Sprintf("%x.json", sha1.Sum([]byte(slug))))
}

func (m *MeTruyenChu) readCache(slug string) map[int]string {
	urls := map[int]string{}
	if data, err := os.ReadFile(m.cacheFile(slug)); err == nil {
		_ = json.Unmarshal(data, &urls)
	}
	for n, path := range urls {
		if match := meTruyenChuChapterRe.FindStringSubmatch(path); match == nil || match[1] != slug {
			delete(urls, n)
		}
	}
	return urls
}

// writeCache is best effort: without it the next run only walks further
func (m *MeTruyenChu) writeCache(slug string) {
	file := m.cacheFile(slug)
	if file == "" {
		return
	}
	if data, err := json.Marshal(m.urls); err == nil && os.MkdirAll(filepath.Dir(file), 0o755) == nil {
		_ = os.WriteFile(file, data, 0o644)
	}
}
