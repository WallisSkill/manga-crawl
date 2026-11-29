// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTruyenDich(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/doc-truyen/a-novel":
			fmt.Fprint(w, `<meta property="og:image" content="https://cdn.test/cover.webp"><h1>A Novel</h1>
<div>Số chương 1,600</div><a href="/doc-truyen/a-novel/chuong-1">1</a><a href="/doc-truyen/a-novel/chuong-1600">1600</a>`)
		case "/doc-truyen/a-novel/chuong-800":
			fmt.Fprint(w, `<h1>Thủ Động Lão Giả Tuế Nguyệt</h1><section><div id="original-content-tab"><div>
<p>Ch ư ơ ng 800 th ủ đ ộ ng l ã o gi ả n ă m th á ng</p><p>Á m h ứ ng kh ở i th ế l ự c, tr ả i r ộ ng to à n b ộ thi đ ấ u đ ặ c tinh.</p></div></div></section>`)
		default:
			http.NotFound(w, r)
		}
	}))
	old := truyenDichBase
	truyenDichBase = srv.URL
	// FetchChapter renders chapter pages in a browser; stub that with a plain
	// GET of the test server so the parsing is tested without one
	oldRender := truyenDichRender
	truyenDichRender = func(u, _ string, _ time.Duration) (string, error) {
		resp, err := http.Get(u)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		return string(b), err
	}
	t.Cleanup(func() { srv.Close(); truyenDichBase = old; truyenDichRender = oldRender })

	d := NewTruyenDich(&Grabber{URL: "https://truyendich.fit/doc-truyen/a-novel/chuong-5", Settings: &Settings{Format: "cbz"}})
	if ok, _ := d.Test(); !ok {
		t.Fatal("not matched")
	}
	if title, err := d.FetchTitle(); err != nil || title != "A Novel" {
		t.Fatalf("title = %q, %v", title, err)
	}
	if d.CoverURL() != "https://cdn.test/cover.webp" || d.SourceURL() != srv.URL+"/doc-truyen/a-novel" {
		t.Errorf("cover %q, source %q", d.CoverURL(), d.SourceURL())
	}
	chapters, errs := d.FetchChapters()
	if len(errs) > 0 || len(chapters) != 1600 {
		t.Fatalf("%d chapters, %v", len(chapters), errs)
	}
	c, err := d.FetchChapter(chapters[799])
	if err != nil {
		t.Fatal(err)
	}
	want := "Chương 800 thủ động lão giả năm tháng\n\nÁm hứng khởi thế lực, trải rộng toàn bộ thi đấu đặc tinh."
	if c.Text != want || c.TextTitle != "Chương 800: Thủ Động Lão Giả Tuế Nguyệt" {
		t.Errorf("text = %q\ntitle = %q", c.Text, c.TextTitle)
	}
	if ok, _ := NewTruyenDich(&Grabber{URL: "https://truyendich.fit/kham-pha"}).Test(); ok {
		t.Error("a page that is no series matched")
	}
}
