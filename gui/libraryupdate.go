// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
)

// sameName compares two series names by their letters and digits, which is
// what a file name keeps of a title
func sameName(a, b string) bool {
	key := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}
	return key(a) != "" && key(a) == key(b)
}

// librarySeries finds a series of the library by its first chapter's path. It
// also returns the folder its chapters are in, and the title their names start
// with, which a site has to give for its chapters to belong there
func (a *App) librarySeries(first string) (s LibrarySeriesDTO, dir, title string, err error) {
	root := a.libraryRoot()
	lib, err := scanLibrary(root)
	if err != nil {
		return s, "", "", err
	}
	for _, s := range lib.Series {
		if s.Chapters[0].Path == first {
			return s, filepath.Dir(filepath.Join(root, filepath.FromSlash(first))), looseSeriesName(path.Base(first)), nil
		}
	}
	return s, "", "", uiErr("errors.seriesMissing", nil, nil)
}

// SetSeriesSource sets the link a series of the library is updated from. It's
// taken only when the site's title is the series' name, so another series'
// chapters can't land in its folder.
func (a *App) SetSeriesSource(first, link string) error {
	link = strings.TrimSpace(link)
	if link == "" {
		return uiErr("errors.enterURL", nil, nil)
	}
	_, dir, title, err := a.librarySeries(first)
	if err != nil {
		return err
	}
	settings := a.ctrl.Settings()
	site, errs := grabber.NewSite(link, &settings)
	if site == nil {
		reason := link
		if len(errs) > 0 {
			reason = errs[0].Error()
		}
		return uiErr("errors.sourceUnsupported", map[string]any{"reason": reason}, nil)
	}
	found, err := site.FetchTitle()
	if err != nil {
		return err
	}
	if !sameName(found, title) {
		return uiErr("errors.sourceMismatch", map[string]any{"found": found, "series": title}, nil)
	}
	if source := core.SourceURL(site); source != "" {
		link = source
	}
	if err := core.SaveSource(dir, found, link); err != nil {
		return err
	}
	// the cover is the link's, whatever was there. The link is saved without it too
	_, _ = core.SaveCover(site, found, dir, true)
	return nil
}

// UpdateSeries loads a series of the library from the link it remembers, to be
// downloaded into its own folder, and selects the chapters that aren't there
// yet. It returns how many those are; the download panel shows the list.
func (a *App) UpdateSeries(first string) (int, error) {
	s, dir, title, err := a.librarySeries(first)
	if err != nil {
		return 0, err
	}
	if s.Source == "" {
		return 0, uiErr("errors.sourceMissing", nil, nil)
	}
	if err := a.ctrl.ConfigureLoad(func(g *grabber.Settings) { g.SeriesDir = dir }, s.Source); err != nil {
		return 0, err
	}
	err = a.ctrl.FinishLoad(s.Source)
	defer func() { a.sink.Emit("chapters", a.Chapters()) }()
	if err != nil {
		return 0, err
	}
	series := a.ctrl.Series()
	if !sameName(series.Title, title) {
		err := uiErr("errors.sourceMismatch", map[string]any{"found": series.Title, "series": title}, nil)
		a.ctrl.abortLoad(err)
		return 0, err
	}
	_, _ = core.SaveCover(series.Site, series.Title, dir, false)
	var missing []int
	for i, chap := range series.Chapters {
		if !chapterSaved(dir, series, chap) {
			missing = append(missing, i)
		}
	}
	if err := a.ctrl.SetAll(false); err != nil {
		return 0, err
	}
	return len(missing), a.ctrl.SetSelectedMany(missing, true)
}

// chapterSaved reports whether the chapter's file is in dir, in any format
func chapterSaved(dir string, series *core.Series, chap grabber.Filterable) bool {
	for _, format := range []string{packer.FormatCBZ, packer.FormatEPUB, packer.FormatTXT, packer.FormatCBR, packer.FormatRaw} {
		name, err := packer.ChapterName(series.Title, series.Site.GetFilenameTemplate(), format, grabber.ChapterOf(chap))
		if err == nil && packer.Exists(dir, name) {
			return true
		}
	}
	return false
}
