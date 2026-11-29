// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFiles(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		full := filepath.Join(root, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func exists(root, name string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
	return err == nil
}

func TestDeleteChapters(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root,
		"One/One 1 - Chapter 1.cbz", "One/One 2 - Chapter 2.cbz", "One/One - cover.jpg", "One/One - source.json",
		"One/One 3/001.jpg", "notes.txt", "Two/Two 1.cbz")

	// a chapter, and an image folder, out of three
	n, err := deleteChapters(root, []string{"One/One 1 - Chapter 1.cbz", "One/One 3"})
	if err != nil || n != 2 {
		t.Fatalf("deleted %d, %v", n, err)
	}
	if exists(root, "One/One 1 - Chapter 1.cbz") || exists(root, "One/One 3") {
		t.Error("a chapter is still there")
	}
	if !exists(root, "One/One 2 - Chapter 2.cbz") || !exists(root, "One/One - cover.jpg") {
		t.Error("the series lost what it keeps")
	}
	// the last chapter takes the cover, the link and the folder with it
	if _, err := deleteChapters(root, []string{"One/One 2 - Chapter 2.cbz"}); err != nil {
		t.Fatal(err)
	}
	if exists(root, "One") {
		t.Error("the series' folder is still there")
	}
	// what isn't a chapter, or isn't in the library, is never removed
	for _, rel := range []string{"notes.txt", "../outside.cbz", "Two"} {
		if _, err := deleteChapters(root, []string{rel}); err == nil {
			t.Errorf("%s was deleted", rel)
		}
	}
	if !exists(root, "notes.txt") || !exists(root, "Two/Two 1.cbz") {
		t.Error("something else went")
	}
}

func TestDeleteSeries(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root,
		"Novel (VNTQ)/Novel (VNTQ) 1.epub", "Novel (VNTQ)/Novel (VNTQ) 2.epub", "Novel (VNTQ)/Novel (VNTQ) - cover.jpg",
		"Loose 1.cbz", "Loose 2.cbz", "Loose - cover.png", "Other 1.cbz", "Other - cover.png")
	lib, err := scanLibrary(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range lib.Series {
		if s.Name == "Other" {
			continue
		}
		dir := filepath.Dir(filepath.Join(root, filepath.FromSlash(s.Chapters[0].Path)))
		if n, err := deleteSeries(root, s, dir, looseSeriesName(filepath.Base(s.Chapters[0].Path))); err != nil || n != 2 {
			t.Fatalf("%s: deleted %d, %v", s.Name, n, err)
		}
	}
	if exists(root, "Novel (VNTQ)") || exists(root, "Loose 1.cbz") || exists(root, "Loose - cover.png") {
		t.Error("a series is still there")
	}
	if !exists(root, "Other 1.cbz") || !exists(root, "Other - cover.png") {
		t.Error("another series went")
	}
}
