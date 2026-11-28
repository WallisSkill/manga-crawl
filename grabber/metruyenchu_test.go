// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// fakeNovelSite serves a novel of 1-20 without chapter 13, whose series page
// links only 1 and 18-20, as the site's does
func fakeNovelSite(t *testing.T) (*atomic.Int32, func() *MeTruyenChu) {
	t.Helper()
	var readers atomic.Int32
	path := func(n int) string {
		if n < 1 || n > 20 {
			return "javascript:void(0)"
		}
		return fmt.Sprintf("/a-novel/chuong-%02d-id%d", n, n*7)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a-novel" {
			fmt.Fprintf(w, `<h1 itemprop="name">A Novel</h1><a href="/other/chuong-99-x">no</a>`)
			for _, n := range []int{1, 20, 19, 18} {
				fmt.Fprintf(w, `<a href='%s'>c</a>`, path(n))
			}
			return
		}
		for n := 1; n <= 20; n++ {
			if r.URL.Path != path(n) || n == 13 {
				continue
			}
			readers.Add(1)
			prev, next := n-1, n+1
			if prev == 13 {
				prev = 12
			}
			if next == 13 {
				next = 14
			}
			fmt.Fprintf(w, `<div id="vungdoc"><h2 class="current-chapter"><a>Chương %d: T&amp;T</a></h2>
<div class="truyen"><script>ad()</script><p>One %d.<br>Two  <b>bold</b>.</p><p>&nbsp;</p><p>Three</p><a href="x">ad</a></div></div>
<script>var prevChap = '%s'; var nextChap = '%s';</script>`, n, n, path(prev), path(next))
			return
		}
		http.NotFound(w, r)
	}))
	oldBase, oldDir, dir := meTruyenChuBase, meTruyenChuCacheDir, t.TempDir()
	meTruyenChuBase, meTruyenChuCacheDir = srv.URL, func() string { return dir }
	t.Cleanup(func() { srv.Close(); meTruyenChuBase, meTruyenChuCacheDir = oldBase, oldDir })
	return &readers, func() *MeTruyenChu {
		return NewMeTruyenChu(&Grabber{URL: "https://metruyenchu.com.vn/a-novel/chuong-04-id28", Settings: &Settings{Format: "cbz"}})
	}
}

func TestMeTruyenChuListsAndWalks(t *testing.T) {
	readers, site := fakeNovelSite(t)
	m := site()
	title, err := m.FetchTitle()
	if err != nil || title != "A Novel" {
		t.Fatalf("title = %q, %v", title, err)
	}
	chapters, errs := m.FetchChapters()
	if len(errs) > 0 || len(chapters) != 20 {
		t.Fatalf("%d chapters, %v", len(chapters), errs)
	}
	fetch := func(n int) *Chapter {
		t.Helper()
		c, err := m.FetchChapter(chapters[n-1])
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := fetch(6)
	if want := "One 6.\n\nTwo bold.\n\nThree"; c.Text != want || c.TextTitle != "Chương 6: T&T" {
		t.Errorf("text = %q, title = %q", c.Text, c.TextTitle)
	}
	// from the pasted chapter 4, not from 1
	if n := readers.Load(); n != 3 {
		t.Errorf("%d readers fetched for chapter 6, want 3", n)
	}
	fetch(5) // passed on the way
	if n := readers.Load(); n != 3 {
		t.Errorf("a walked chapter was fetched again (%d)", n)
	}
	if c := fetch(16); !strings.HasPrefix(c.Text, "One 16.") {
		t.Errorf("backwards walk gave %q", c.Text)
	}
	if _, err := m.FetchChapter(chapters[12]); err == nil {
		t.Error("chapter 13 doesn't exist")
	}

	// a later run starts from the URLs this one met
	readers.Store(0)
	again := site()
	if _, err := again.FetchChapter(chapters[15]); err != nil {
		t.Fatal(err)
	}
	if n := readers.Load(); n != 1 {
		t.Errorf("%d readers fetched with a cached URL, want 1", n)
	}
}

func TestMeTruyenChuFormat(t *testing.T) {
	for in, want := range map[string]string{"cbz": "epub", "epub": "epub", "raw": "txt"} {
		if got := NewMeTruyenChu(&Grabber{Settings: &Settings{Format: in}}).GetFormat(); got != want {
			t.Errorf("%s gives %s, want %s", in, got, want)
		}
	}
}
