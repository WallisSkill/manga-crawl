// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

// Deleting from the library, to free space: a chapter's file (or image folder),
// or a whole series with its cover and saved link. Only what the library lists
// as a chapter is ever removed, and only inside the library's folder; folders
// are removed only once they're empty.

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/elboletaire/manga-downloader/core"
)

// removeChapter deletes one chapter of the library at root, by its path
func removeChapter(root, rel string) error {
	full, err := resolveInRoot(root, rel)
	if err != nil {
		return err
	}
	info, err := os.Stat(full)
	if err != nil {
		return err
	}
	if chapterKind(full, info) == "" {
		return uiErr("errors.notChapter", nil, nil)
	}
	if info.IsDir() {
		return os.RemoveAll(full)
	}
	return os.Remove(full)
}

// removeSeriesFiles deletes the cover and the saved link of the series title
// in dir (any series' with title ""), and dir itself and its parents up to
// root once they're empty
func removeSeriesFiles(root, dir, title string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			continue
		}
		match := func(series string) bool { return title == "" || sameName(series, title) }
		if (isCover(name) && match(coverSeries(name))) ||
			(strings.HasSuffix(name, core.SourceSuffix) && match(strings.TrimSuffix(name, core.SourceSuffix))) {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
	for d := dir; d != root && strings.HasPrefix(d, root+string(filepath.Separator)); d = filepath.Dir(d) {
		// os.Remove only removes an empty folder
		if os.Remove(d) != nil {
			break
		}
	}
}

// deleteChapters deletes chapters of the library at root, by their paths, and
// returns how many it deleted. A folder left with no chapter loses the cover
// and link of its series, then the folder itself once it's empty.
func deleteChapters(root string, chapters []string) (int, error) {
	deleted := 0
	dirs := map[string]bool{}
	var err error
	for _, rel := range chapters {
		if err = removeChapter(root, rel); err != nil {
			break
		}
		deleted++
		full, _ := resolveInRoot(root, rel)
		dirs[filepath.Dir(full)] = true
	}
	if len(dirs) == 0 {
		return deleted, err
	}
	left := map[string]bool{}
	if lib, scanErr := scanLibrary(root); scanErr == nil {
		for _, s := range lib.Series {
			for _, c := range s.Chapters {
				left[filepath.Dir(filepath.Join(root, filepath.FromSlash(c.Path)))] = true
			}
		}
	}
	for dir := range dirs {
		if dir != root && !left[dir] {
			removeSeriesFiles(root, dir, "")
		}
	}
	return deleted, err
}

// DeleteChapters deletes chapters of the library, by their paths, and returns
// how many it deleted
func (a *App) DeleteChapters(chapters []string) (int, error) {
	// Windows can't delete a file the reader still has open
	a.lib.closeAll()
	deleted, err := deleteChapters(a.libraryRoot(), chapters)
	a.sink.Emit("library", nil)
	return deleted, err
}

// DeleteSeries deletes every chapter of a series of the library, found by its
// first chapter's path, with its cover and saved link. It returns how many
// chapters it deleted.
func (a *App) DeleteSeries(first string) (int, error) {
	s, dir, title, err := a.librarySeries(first)
	if err != nil {
		return 0, err
	}
	a.lib.closeAll()
	deleted, err := deleteSeries(a.libraryRoot(), s, dir, title)
	a.sink.Emit("library", nil)
	return deleted, err
}

// deleteSeries deletes a series' chapters, and its cover and saved link (named
// after title) in its folder dir, the folder too once it's empty
func deleteSeries(root string, s LibrarySeriesDTO, dir, title string) (int, error) {
	paths := make([]string, len(s.Chapters))
	for i, c := range s.Chapters {
		paths[i] = c.Path
	}
	deleted, err := deleteChapters(root, paths)
	if err == nil {
		removeSeriesFiles(root, dir, title)
	}
	return deleted, err
}
