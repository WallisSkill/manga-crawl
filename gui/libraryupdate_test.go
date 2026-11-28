// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elboletaire/manga-downloader/core"
)

func TestSameName(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Đỉnh Cấp Khí Vận, Lặng Lẽ", "đỉnh cấp khí vận lặng lẽ", true},
		{"Re:Zero?", "Re;Zero_", true},
		{"Thi Vương (VNTQ)", "Thi Vương", false},
		{"One Piece", "One Punch", false},
		{"", "", false},
	} {
		if got := sameName(c.a, c.b); got != c.want {
			t.Errorf("sameName(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestLibraryRemembersSources(t *testing.T) {
	root := t.TempDir()
	writeCBZ(t, filepath.Join(root, "my folder", "Comic, A 1 - Chapter 1.cbz"), "000.jpg")
	writeCBZ(t, filepath.Join(root, "Novel 1 - Chapter 1.epub"), "x")
	writeCBZ(t, filepath.Join(root, "Plain", "Plain 1 - Chapter 1.cbz"), "000.jpg")
	if err := core.SaveSource(filepath.Join(root, "my folder"), "Comic, A", "https://example.com/a"); err != nil {
		t.Fatal(err)
	}
	if err := core.SaveSource(root, "Novel", "https://example.com/n"); err != nil {
		t.Fatal(err)
	}
	// not a web link: nothing is remembered, and one written by hand isn't read
	_ = core.SaveSource(filepath.Join(root, "Plain"), "Plain", "file:///etc/passwd")
	os.WriteFile(filepath.Join(root, "Plain", "Plain"+core.SourceSuffix), []byte(`{"url":"javascript:alert(1)"}`), 0o644)

	lib, err := scanLibrary(root)
	if err != nil || len(lib.Series) != 3 {
		t.Fatalf("%v, %v", lib.Series, err)
	}
	want := map[string]string{"my folder": "https://example.com/a", "Novel": "https://example.com/n", "Plain": ""}
	for _, s := range lib.Series {
		if s.Source != want[s.Name] || len(s.Chapters) != 1 {
			t.Errorf("%s: source %q, %d chapters", s.Name, s.Source, len(s.Chapters))
		}
	}
}
