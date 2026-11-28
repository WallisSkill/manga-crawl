// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVietNamThuQuan(t *testing.T) {
	page := func(n int) string {
		return fmt.Sprintf(`<img id="vntqCoverImg" src="/covers/a%%20b.jpg"><h1 class="vntq-reader-title">A Book</h1><div class="chuongso_a"> Chương %d </div><div class="tuahoi_a">Name</div>
<h1 class="vntq-reader-title">❊ ❊ ❊</h1><div class="vntq-text-content" id="vntqTextContent"><p>One %d. </p><p class="vntq-separator">...</p><p>Two</p></div>
<h3>Mục lục (250 chương)</h3><a class="vntq-toc-item" href="/TacPham/a-book-1/chuong-100">c</a>`, n, n)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/TacPham/a-book-1":
			fmt.Fprint(w, page(1))
		case "/TacPham/a-book-1/chuong-201":
			fmt.Fprint(w, page(201))
		default:
			http.NotFound(w, r)
		}
	}))
	old := vietNamThuQuanBase
	vietNamThuQuanBase = srv.URL
	t.Cleanup(func() { srv.Close(); vietNamThuQuanBase = old })

	v := NewVietNamThuQuan(&Grabber{URL: "https://vietnamthuquan.eu/TacPham/a-book-1/chuong-7", Settings: &Settings{Format: "cbz"}})
	if ok, _ := v.Test(); !ok {
		t.Fatal("not matched")
	}
	if title, err := v.FetchTitle(); err != nil || title != "A Book (VNTQ)" {
		t.Fatalf("title = %q, %v", title, err)
	}
	if got := v.CoverURL(); got != srv.URL+"/covers/a%20b.jpg" {
		t.Errorf("cover = %q", got)
	}
	chapters, errs := v.FetchChapters()
	if len(errs) > 0 || len(chapters) != 250 {
		t.Fatalf("%d chapters, %v", len(chapters), errs)
	}
	for _, n := range []int{1, 201} {
		c, err := v.FetchChapter(chapters[n-1])
		if err != nil {
			t.Fatal(err)
		}
		if want := fmt.Sprintf("One %d.\n\n...\n\nTwo", n); c.Text != want || c.TextTitle != fmt.Sprintf("Chương %d: Name", n) {
			t.Errorf("text = %q, title = %q", c.Text, c.TextTitle)
		}
	}
	if ok, _ := NewVietNamThuQuan(&Grabber{URL: "https://vietnamthuquan.eu/chuviet"}).Test(); ok {
		t.Error("a page that is no book matched")
	}
}
