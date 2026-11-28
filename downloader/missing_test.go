// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package downloader

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/elboletaire/manga-downloader/grabber"
)

func TestFetchChapterSkipsMissingPages(t *testing.T) {
	jpeg := []byte{0xff, 0xd8, 0xff, 0xe0, 0, 0x10, 'J', 'F', 'I', 'F'}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/2.jpg" {
			http.NotFound(w, r)
			return
		}
		w.Write(jpeg)
	}))
	defer srv.Close()
	site := &fetchChapterTestSite{Grabber: &grabber.Grabber{URL: srv.URL, Settings: &grabber.Settings{MaxConcurrency: grabber.MaxConcurrency{Chapters: 1, Pages: 2}}}}
	pages := func(skip bool) *grabber.Chapter {
		c := &grabber.Chapter{Title: "Chapter 1"}
		for i, p := range []string{"/1.jpg", "/2.jpg", "/3.jpg"} {
			c.Pages = append(c.Pages, grabber.Page{Number: int64(i + 1), URL: srv.URL + p, SkipMissing: skip})
		}
		return c
	}
	files, err := FetchChapter(context.Background(), site, pages(true), func(_, _ int, _ error) {})
	if err != nil || len(files) != 2 || files[0].Page != 1 || files[1].Page != 3 {
		t.Fatalf("files %v, %v", files, err)
	}
	if _, err := FetchChapter(context.Background(), site, pages(false), func(_, _ int, _ error) {}); err == nil {
		t.Error("a missing page passed without SkipMissing")
	}
}
