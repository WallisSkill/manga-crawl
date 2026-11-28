// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elboletaire/manga-downloader/packer"
)

// what the packer writes is what the reader reads back
func TestReadTextRoundTrip(t *testing.T) {
	texts := []packer.TextChapter{
		{Label: "Chương 1: <A> & B", Paragraphs: []string{"\"Một\" < hai", "Ba & bốn"}},
		{Label: "Chương 2", Paragraphs: []string{"Năm"}},
	}
	want := []LibraryTextDTO{
		{Title: "Chương 1: <A> & B", Paragraphs: []string{"\"Một\" < hai", "Ba & bốn"}},
		{Title: "Chương 2", Paragraphs: []string{"Năm"}},
	}
	dir := t.TempDir()
	noop := func(_, _ int) {}
	epub, txt := filepath.Join(dir, "a.epub"), filepath.Join(dir, "a.txt")
	if err := packer.ArchiveTextEPUB(epub, packer.EPUBInfo{Title: "T", Series: "S"}, texts, noop); err != nil {
		t.Fatal(err)
	}
	if err := packer.SaveTXT(txt, texts, noop); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{epub, txt} {
		got, err := readText(file)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %#v", filepath.Base(file), got)
		}
	}
}

func TestXHTMLTextDropsMarkup(t *testing.T) {
	got := xhtmlText([]byte(`<html><head><title>x</title></head><body><h1>T</h1><script>alert(1)</script><p>a&nbsp;<i>b</i><br/>c</p></body></html>`))
	want := LibraryTextDTO{Title: "T", Paragraphs: []string{"a b", "c"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v", got)
	}
}
