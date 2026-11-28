// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// SeriesDir is the folder a series' files are saved in with Settings.SeriesFolder:
// its own one inside outDir. An outDir that already is the series' folder is used
// as it is, unless an earlier run nested one there, which goes on being used so
// its files are still found.
func SeriesDir(outDir, title string) string {
	name := SeriesFolderName(title)
	nested := filepath.Join(outDir, name)
	if abs, err := filepath.Abs(outDir); err == nil && strings.EqualFold(filepath.Base(abs), name) {
		if info, err := os.Stat(nested); err != nil || !info.IsDir() {
			return outDir
		}
	}
	return nested
}

// SeriesFolderName is the folder a series' files go into with
// Settings.SeriesFolder: its title, with the characters no file system takes
// (Windows' are the strictest) replaced, and without the trailing dots and
// spaces Windows drops
func SeriesFolderName(title string) string {
	name := strings.Map(func(r rune) rune {
		switch {
		case r == '/' || r == 92 || r == '|':
			return '_'
		case r == ':':
			return ';'
		case r == '?' || r == '*' || r == '<' || r == '>':
			return '_'
		case r == '"':
			return '\''
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, title)
	name = strings.TrimRight(strings.TrimSpace(name), ". ")
	if name == "" {
		return "Untitled"
	}
	return name
}
