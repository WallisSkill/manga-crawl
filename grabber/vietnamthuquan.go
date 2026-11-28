// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
	"github.com/elboletaire/manga-downloader/http"
)

// VietNamThuQuan is a grabber for vietnamthuquan.eu (Vietnamese books and web
// novels): chapters are text (Chapter.Text). A book's page is its first chapter,
// and says how many there are; the others are /TacPham/{slug}/chuong-N. Its table
// of contents renders only the first hundred.
type VietNamThuQuan struct {
	*Grabber
	once  sync.Once
	err   error
	title string
	cover string
	count int
}

// VietNamThuQuanChapter represents a VietNamThuQuan chapter
type VietNamThuQuanChapter struct {
	Chapter
}

var (
	vietNamThuQuanPathRe  = regexp.MustCompile(`(?i)^/TacPham/([^/]+)`)
	vietNamThuQuanCountRe = regexp.MustCompile(`Mục lục \((\d+)`)
	vietNamThuQuanTocRe   = regexp.MustCompile(`/chuong-(\d+)/?$`)
)

// vietNamThuQuanBase is the site's origin; a var for the tests
var vietNamThuQuanBase = "https://vietnamthuquan.eu"

func NewVietNamThuQuan(g *Grabber) *VietNamThuQuan {
	return &VietNamThuQuan{Grabber: g}
}

// Test returns true for a book's or a chapter's URL on vietnamthuquan.eu
func (v *VietNamThuQuan) Test() (bool, error) {
	u, err := url.Parse(v.URL)
	if err != nil {
		return false, err
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	return host == "vietnamthuquan.eu" && vietNamThuQuanPathRe.MatchString(u.Path), nil
}

// GetFormat returns "txt" for raw output and "epub" for any other, as MeTruyenChu's does
func (v *VietNamThuQuan) GetFormat() string {
	if v.Settings.Format == "raw" {
		return "txt"
	}
	return "epub"
}

// GetReadingDirection is always left to right for Vietnamese text
func (v *VietNamThuQuan) GetReadingDirection() string { return "ltr" }

func (v *VietNamThuQuan) bookURL() string {
	u, err := url.Parse(v.URL)
	if err != nil {
		return ""
	}
	match := vietNamThuQuanPathRe.FindStringSubmatch(u.Path)
	if match == nil {
		return ""
	}
	return vietNamThuQuanBase + "/TacPham/" + match[1]
}

func (v *VietNamThuQuan) load() error {
	v.once.Do(func() { v.err = v.fetchBook() })
	return v.err
}

func (v *VietNamThuQuan) fetchBook() error {
	book := v.bookURL()
	if book == "" {
		return errSeriesNotFound(v.URL)
	}
	body, err := http.GetText(http.RequestParams{URL: book})
	if err != nil {
		return err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return err
	}
	title := sanitizeTitle(doc.Find("h1.vntq-reader-title").First().Text())
	if title == "" {
		return errSeriesNotFound(v.URL)
	}
	// other sites carry the same novels in other translations: the name keeps
	// this one's files in a folder of their own
	v.title = title + " (VNTQ)"
	v.cover = absoluteURL(vietNamThuQuanBase, doc.Find("#vntqCoverImg").First().AttrOr("src", ""))
	if match := vietNamThuQuanCountRe.FindStringSubmatch(body); match != nil {
		v.count, _ = strconv.Atoi(match[1])
	}
	doc.Find("a.vntq-toc-item").Each(func(_ int, s *goquery.Selection) {
		if match := vietNamThuQuanTocRe.FindStringSubmatch(s.AttrOr("href", "")); match != nil {
			n, _ := strconv.Atoi(match[1])
			v.count = max(v.count, n)
		}
	})
	// a book of a single text has no table of contents
	v.count = max(v.count, 1)
	return nil
}

// FetchTitle returns the book's title
func (v *VietNamThuQuan) FetchTitle() (string, error) {
	err := v.load()
	return v.title, err
}

// CoverURL returns the book's cover
func (v *VietNamThuQuan) CoverURL() string {
	_ = v.load()
	return v.cover
}

// FetchChapters lists the book's chapters, by number
func (v *VietNamThuQuan) FetchChapters() (chapters Filterables, errs []error) {
	if err := v.load(); err != nil {
		return nil, []error{err}
	}
	for n := 1; n <= v.count; n++ {
		chapters = append(chapters, &VietNamThuQuanChapter{Chapter{
			Number: float64(n),
			Title:  NumberLabel(float64(n)),
			ID:     strconv.Itoa(n),
		}})
	}
	return chapters, nil
}

// FetchChapter returns the chapter's text
func (v *VietNamThuQuan) FetchChapter(f Filterable) (*Chapter, error) {
	n := strconv.Itoa(int(f.GetNumber()))
	book := v.bookURL()
	target := book + "/chuong-" + n
	if n == "1" {
		// also right for a book of a single text
		target = book
	}
	body, err := http.GetText(http.RequestParams{URL: target, Referer: book})
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	text, err := novelParagraphs(doc.Find("#vntqTextContent").First())
	if err != nil {
		return nil, err
	}
	heading := sanitizeTitle(doc.Find(".chuongso_a").First().Text())
	if name := sanitizeTitle(doc.Find(".tuahoi_a").First().Text()); name != "" {
		heading = strings.TrimPrefix(heading+": "+name, ": ")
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
