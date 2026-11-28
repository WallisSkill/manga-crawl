// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"archive/zip"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func writeCBZ(t *testing.T, path string, pages ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, p := range pages {
		e, _ := w.Create(p)
		e.Write([]byte("img:" + p))
	}
	w.Close()
	f.Close()
}

func TestScanLibrary(t *testing.T) {
	root := t.TempDir()
	writeCBZ(t, filepath.Join(root, "Đỉnh Cấp", "Đỉnh Cấp 10 - Chapter 10.cbz"), "000.jpg")
	writeCBZ(t, filepath.Join(root, "Đỉnh Cấp", "Đỉnh Cấp 9 - Chapter 9.cbz"), "000.jpg")
	writeCBZ(t, filepath.Join(root, "Đỉnh Cấp", "Đỉnh Cấp 9.5 - Chapter 9.5.cbz"), "000.jpg")
	// a loose file of the same series joins its folder, another one makes its own
	writeCBZ(t, filepath.Join(root, "Đỉnh Cấp 8 - Chapter 8.cbz"), "000.jpg")
	writeCBZ(t, filepath.Join(root, "One Piece 1095 - Chapter 1095.cbz"), "000.jpg")
	os.WriteFile(filepath.Join(root, "notes.txt"), []byte("x"), 0o644)
	// a raw chapter folder
	os.MkdirAll(filepath.Join(root, "Raw Series", "Raw Series 1 - Chapter 1"), 0o755)
	os.WriteFile(filepath.Join(root, "Raw Series", "Raw Series 1 - Chapter 1", "000.png"), []byte("png"), 0o644)
	os.MkdirAll(filepath.Join(root, "empty"), 0o755)
	// a loose folder of photos and a zip are not chapters
	os.MkdirAll(filepath.Join(root, "photos"), 0o755)
	os.WriteFile(filepath.Join(root, "photos", "a.jpg"), []byte("jpg"), 0o644)
	writeCBZ(t, filepath.Join(root, "backup.zip"), "a.jpg")

	lib, err := scanLibrary(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, s := range lib.Series {
		for _, c := range s.Chapters {
			got[s.Name] = append(got[s.Name], c.Name)
		}
	}
	want := map[string][]string{
		"Đỉnh Cấp":   {"Đỉnh Cấp 8 - Chapter 8", "Đỉnh Cấp 9 - Chapter 9", "Đỉnh Cấp 9.5 - Chapter 9.5", "Đỉnh Cấp 10 - Chapter 10"},
		"One Piece":  {"One Piece 1095 - Chapter 1095"},
		"Raw Series": {"Raw Series 1 - Chapter 1"},
	}
	if len(got) != len(want) {
		t.Fatalf("series = %v, want %v", got, want)
	}
	for name, chapters := range want {
		if len(got[name]) != len(chapters) {
			t.Fatalf("%s = %v, want %v", name, got[name], chapters)
		}
		for i := range chapters {
			if got[name][i] != chapters[i] {
				t.Errorf("%s[%d] = %q, want %q", name, i, got[name][i], chapters[i])
			}
		}
	}
}

func TestLibraryServesPagesInOrder(t *testing.T) {
	root := t.TempDir()
	writeCBZ(t, filepath.Join(root, "S", "S 1.cbz"), "10.jpg", "2.jpg", "1.webp", "ComicInfo.xml")
	l := newLibrary(func() string { return root })
	defer l.closeAll()

	urls, err := l.pages("S/S 1.cbz")
	if err != nil {
		t.Fatal(err)
	}
	if len(urls) != 3 {
		t.Fatalf("pages = %v", urls)
	}
	for i, want := range []string{"img:1.webp", "img:2.jpg", "img:10.jpg"} {
		rec := httptest.NewRecorder()
		l.ServeHTTP(rec, httptest.NewRequest("GET", urls[i], nil))
		body, _ := io.ReadAll(rec.Body)
		if string(body) != want {
			t.Errorf("page %d = %q, want %q", i, body, want)
		}
	}
	rec := httptest.NewRecorder()
	l.ServeHTTP(rec, httptest.NewRequest("GET", urls[0], nil))
	if ct := rec.Header().Get("Content-Type"); ct != "image/webp" {
		t.Errorf("content type = %q", ct)
	}
}

func TestLibraryRefusesPathsOutsideRoot(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"../x.cbz", "S/../../x.cbz", "", ".", ".."} {
		if _, err := resolveInRoot(root, rel); err == nil {
			t.Errorf("%q was resolved", rel)
		}
	}
	if _, err := resolveInRoot(root, "S/S 1.cbz"); err != nil {
		t.Error(err)
	}
}

func TestNaturalLess(t *testing.T) {
	for _, c := range [][2]string{{"Ch 9", "Ch 10"}, {"Ch 10", "Ch 10.5"}, {"a", "b"}, {"S 2 - x", "S 11 - x"}} {
		if !naturalLess(c[0], c[1]) || naturalLess(c[1], c[0]) {
			t.Errorf("%q < %q failed", c[0], c[1])
		}
	}
}

// a download folder picked inside the library nested a folder of its own name
func TestScanLibraryReadsNestedSeries(t *testing.T) {
	root := t.TempDir()
	writeCBZ(t, filepath.Join(root, "Novel", "Novel", "Novel 1 - Chapter 1.epub"), "x")
	writeCBZ(t, filepath.Join(root, "Novel", "Novel", "Novel 2 - Chapter 2.epub"), "x")
	writeCBZ(t, filepath.Join(root, "Novel", "Other", "Other 1 - Chapter 1.cbz"), "000.jpg")
	writeCBZ(t, filepath.Join(root, "Comic", "Comic 1 - Chapter 1.cbz"), "000.jpg")
	lib, err := scanLibrary(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, s := range lib.Series {
		got[s.Name] = len(s.Chapters)
	}
	if len(got) != 3 || got["Novel"] != 2 || got["Other"] != 1 || got["Comic"] != 1 {
		t.Errorf("series = %v", got)
	}
	if dir := defaultLibraryDir(filepath.Join(root, "Novel")); dir != root {
		t.Errorf("library of a series' own folder = %s", dir)
	}
	if dir := defaultLibraryDir(root); dir != root {
		t.Errorf("library of the download folder = %s", dir)
	}
}

func TestLibraryCovers(t *testing.T) {
	root := t.TempDir()
	writeCBZ(t, filepath.Join(root, "my folder", "Comic, A 1 - Chapter 1.cbz"), "000.jpg")
	os.WriteFile(filepath.Join(root, "my folder", "Comic, A - cover.jpg"), []byte("cover-a"), 0o644)
	writeCBZ(t, filepath.Join(root, "Novel 1 - Chapter 1.epub"), "x")
	os.WriteFile(filepath.Join(root, "Novel - cover.png"), []byte("cover-n"), 0o644)
	writeCBZ(t, filepath.Join(root, "Plain", "Plain 1 - Chapter 1.cbz"), "000.jpg")
	os.WriteFile(filepath.Join(root, "secret.jpg"), []byte("secret"), 0o644)

	lib, err := scanLibrary(root)
	if err != nil || len(lib.Series) != 3 {
		t.Fatalf("%v, %v", lib.Series, err)
	}
	l := newLibrary(func() string { return root })
	defer l.closeAll()
	get := func(u string) (int, string) {
		rec := httptest.NewRecorder()
		l.ServeHTTP(rec, httptest.NewRequest("GET", u, nil))
		return rec.Code, rec.Body.String()
	}
	want := map[string]string{"my folder": "cover-a", "Novel": "cover-n", "Plain": "img:000.jpg"}
	for _, s := range lib.Series {
		if len(s.Chapters) != 1 {
			t.Errorf("%s has %d chapters: a cover was listed", s.Name, len(s.Chapters))
		}
		if _, body := get(s.Cover); body != want[s.Name] {
			t.Errorf("%s: cover %s gave %q", s.Name, s.Cover, body)
		}
	}
	for _, c := range []string{"secret.jpg", "../x - cover.jpg"} {
		if code, _ := get("/library/cover?c=" + urlQueryEscape(c)); code != 404 {
			t.Errorf("%s was served (%d)", c, code)
		}
	}
}
