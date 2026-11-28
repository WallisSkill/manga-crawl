// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSeriesFolderName(t *testing.T) {
	for in, want := range map[string]string{
		"Đỉnh Cấp Khí Vận, Lặng Lẽ Tu Luyện Ngàn Năm": "Đỉnh Cấp Khí Vận, Lặng Lẽ Tu Luyện Ngàn Năm",
		`Re:Zero / "Part" <2>?`: `Re;Zero _ 'Part' _2__`,
		"Title... ":             "Title",
		"  ":                    "Untitled",
	} {
		if got := SeriesFolderName(in); got != want {
			t.Errorf("SeriesFolderName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSeriesDir(t *testing.T) {
	root := t.TempDir()
	own := filepath.Join(root, "A Series")
	if got := SeriesDir(root, "A Series"); got != own {
		t.Errorf("in the download folder: %s", got)
	}
	if got := SeriesDir(own, "A Series"); got != own {
		t.Errorf("in its own folder: %s", got)
	}
	nested := filepath.Join(own, "A Series")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := SeriesDir(own, "A Series"); got != nested {
		t.Errorf("with a nested folder of an earlier run: %s", got)
	}
}
