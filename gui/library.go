// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

// The library: what is already downloaded in the output folder, read back for
// the window's reader. Each folder of the output folder is a series (what
// "Series folders" writes), each archive or image folder in it a chapter.
// Archives left loose in the output folder (downloads from before series
// folders) are grouped by the series name their file name starts with.
//
// Pages are served by libraryHandler under /library/page, which the Wails asset
// server calls for every path the embedded frontend doesn't have, so <img>
// tags load them straight from the archive without passing them through the
// bindings as base64.

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/elboletaire/manga-downloader/core"
	"github.com/elboletaire/manga-downloader/grabber"
)

// LibraryChapterDTO is one downloaded chapter
type LibraryChapterDTO struct {
	Name string `json:"name"`
	// Path is relative to the output folder, with forward slashes
	Path string `json:"path"`
	// Kind is cbz, epub, txt or folder; cbr can't be read back
	Kind     string `json:"kind"`
	Readable bool   `json:"readable"`
	Modified int64  `json:"modified"`
}

// LibrarySeriesDTO is one series and its chapters, in reading order
type LibrarySeriesDTO struct {
	Name     string              `json:"name"`
	Chapters []LibraryChapterDTO `json:"chapters"`
	// Cover is the URL of the first readable chapter's first page, "" without one
	Cover string `json:"cover"`
	// Source is the link its new chapters are looked for at, "" when unknown
	Source   string `json:"source"`
	Modified int64  `json:"modified"`
}

// LibraryDTO is the whole library of the output folder
type LibraryDTO struct {
	Root   string             `json:"root"`
	Series []LibrarySeriesDTO `json:"series"`
}

var imageExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".avif": true, ".bmp": true}

// pageTypes don't rely on the system's MIME table, which on Windows comes
// from the registry and often lacks webp and avif
var pageTypes = map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp", ".gif": "image/gif", ".avif": "image/avif", ".bmp": "image/bmp"}

// isCover tells a series' cover file (core.SaveCover) from a page
func isCover(name string) bool {
	return isImage(name) && strings.HasSuffix(strings.TrimSuffix(name, path.Ext(name)), core.CoverSuffix)
}

// coverSeries is the series a cover's file name starts with, to compare
func coverSeries(name string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(name, path.Ext(name)), core.CoverSuffix))
}

func isImage(name string) bool {
	return imageExts[strings.ToLower(path.Ext(name))]
}

// chapterKind says what a library entry is as a chapter, "" when it isn't one
func chapterKind(full string, info os.FileInfo) string {
	if info.IsDir() {
		entries, err := os.ReadDir(full)
		if err != nil {
			return ""
		}
		for _, e := range entries {
			if !e.IsDir() && isImage(e.Name()) && !isCover(e.Name()) {
				return "folder"
			}
		}
		return ""
	}
	switch strings.ToLower(filepath.Ext(full)) {
	case ".cbz":
		return "cbz"
	case ".epub":
		return "epub"
	case ".cbr":
		return "cbr"
	case ".txt":
		// only a series folder's own files, named after it as the packer does
		if strings.HasPrefix(info.Name(), filepath.Base(filepath.Dir(full))+" ") {
			return "txt"
		}
	}
	return ""
}

// looseSeries is the series name a loose file's name starts with: what comes
// before the chapter number ("One Piece 1095 - Chapter 1095.cbz" is One Piece)
var looseSeries = regexp.MustCompile(`^(.*?)\s+(?:Vol\.\s*)?\d+(?:\.\d+)?(?:\s+v\d+)?(?:\s*[-(].*)?$`)

func looseSeriesName(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if m := looseSeries.FindStringSubmatch(base); m != nil && strings.TrimSpace(m[1]) != "" {
		return strings.TrimSpace(m[1])
	}
	return base
}

// naturalLess orders names with their numbers compared as numbers, so
// "Series 9" comes before "Series 10" and "Chapter 10.5" after "Chapter 10"
func naturalLess(a, b string) bool {
	ra, rb := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	i, j := 0, 0
	for i < len(ra) && j < len(rb) {
		if unicode.IsDigit(ra[i]) && unicode.IsDigit(rb[j]) {
			si := i
			for i < len(ra) && (unicode.IsDigit(ra[i]) || (ra[i] == '.' && i+1 < len(ra) && unicode.IsDigit(ra[i+1]))) {
				i++
			}
			sj := j
			for j < len(rb) && (unicode.IsDigit(rb[j]) || (rb[j] == '.' && j+1 < len(rb) && unicode.IsDigit(rb[j+1]))) {
				j++
			}
			na, _ := strconv.ParseFloat(string(ra[si:i]), 64)
			nb, _ := strconv.ParseFloat(string(rb[sj:j]), 64)
			if na != nb {
				return na < nb
			}
			continue
		}
		if ra[i] != rb[j] {
			return ra[i] < rb[j]
		}
		i++
		j++
	}
	return len(ra)-i < len(rb)-j
}

// pageURL is where libraryHandler serves a chapter's page
func pageURL(rel string, index int) string {
	return "/library/page?c=" + urlQueryEscape(rel) + "&i=" + strconv.Itoa(index)
}

func urlQueryEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' || c == '/' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func chapterOf(root, full string, info os.FileInfo, kind string) LibraryChapterDTO {
	rel, _ := filepath.Rel(root, full)
	name := info.Name()
	if !info.IsDir() {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	return LibraryChapterDTO{
		Name:     name,
		Path:     filepath.ToSlash(rel),
		Kind:     kind,
		Readable: kind != "cbr",
		Modified: info.ModTime().UnixMilli(),
	}
}

func finishSeries(s *LibrarySeriesDTO) {
	sort.SliceStable(s.Chapters, func(i, j int) bool { return naturalLess(s.Chapters[i].Name, s.Chapters[j].Name) })
	for _, c := range s.Chapters {
		s.Modified = max(s.Modified, c.Modified)
	}
	for _, c := range s.Chapters {
		if c.Readable {
			s.Cover = pageURL(c.Path, 0)
			break
		}
	}
}

// scanSeriesFolder reads a folder as a series, its chapters being the archives and
// image folders in it. Folders in it that hold archives are series too (a download
// folder picked inside the library), down to depth more levels; one with the
// folder's own name is the same series, nested by an earlier run.
func scanSeriesFolder(root, full, name string, depth int) []LibrarySeriesDTO {
	series := LibrarySeriesDTO{Name: name}
	var others []LibrarySeriesDTO
	inner, _ := os.ReadDir(full)
	for _, ie := range inner {
		ifull := filepath.Join(full, ie.Name())
		iinfo, err := ie.Info()
		if err != nil || strings.HasPrefix(ie.Name(), ".") {
			continue
		}
		if kind := chapterKind(ifull, iinfo); kind != "" {
			series.Chapters = append(series.Chapters, chapterOf(root, ifull, iinfo, kind))
		} else if iinfo.IsDir() && depth > 0 {
			for _, sub := range scanSeriesFolder(root, ifull, ie.Name(), depth-1) {
				if strings.EqualFold(sub.Name, name) {
					series.Chapters = append(series.Chapters, sub.Chapters...)
				} else {
					others = append(others, sub)
				}
			}
		}
	}
	if len(series.Chapters) > 0 {
		finishSeries(&series)
		others = append([]LibrarySeriesDTO{series}, others...)
	}
	return others
}

// scanLibrary reads the library of root
func scanLibrary(root string) (LibraryDTO, error) {
	lib := LibraryDTO{Root: root, Series: []LibrarySeriesDTO{}}
	entries, err := os.ReadDir(root)
	if err != nil {
		return lib, err
	}
	loose := map[string]*LibrarySeriesDTO{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		full := filepath.Join(root, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.IsDir() {
			// a series folder holds chapters
			lib.Series = append(lib.Series, scanSeriesFolder(root, full, e.Name(), 1)...)
			continue
		}
		// only archives count loose
		kind := chapterKind(full, info)
		if kind == "" || kind == "txt" {
			continue
		}
		name := looseSeriesName(e.Name())
		s := loose[name]
		if s == nil {
			s = &LibrarySeriesDTO{Name: name}
			loose[name] = s
		}
		s.Chapters = append(s.Chapters, chapterOf(root, full, info, kind))
	}
	for _, s := range loose {
		finishSeries(s)
		// a series folder of the same name takes the loose files in
		merged := false
		for i := range lib.Series {
			if strings.EqualFold(lib.Series[i].Name, s.Name) {
				lib.Series[i].Chapters = append(lib.Series[i].Chapters, s.Chapters...)
				finishSeries(&lib.Series[i])
				merged = true
				break
			}
		}
		if !merged {
			lib.Series = append(lib.Series, *s)
		}
	}
	setCovers(root, lib.Series)
	sort.SliceStable(lib.Series, func(i, j int) bool { return lib.Series[i].Modified > lib.Series[j].Modified })
	return lib, nil
}

// setCovers gives each series the cover and the link saved from its site: the ones
// next to its chapters, or named after it anywhere in the library (files copied
// loose to a phone). A series without a cover keeps its first page.
func setCovers(root string, series []LibrarySeriesDTO) {
	byDir, byName := map[string]string{}, map[string]string{}
	sourceByDir, sourceByName := map[string]string{}, map[string]string{}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		for _, e := range entries {
			rel := path.Join(dir, e.Name())
			switch {
			case e.IsDir() && depth > 0 && !strings.HasPrefix(e.Name(), "."):
				walk(rel, depth-1)
			case !e.IsDir() && strings.HasSuffix(e.Name(), core.SourceSuffix):
				if source := core.ReadSource(filepath.Join(root, filepath.FromSlash(rel))); source != "" {
					sourceByName[strings.ToLower(strings.TrimSuffix(e.Name(), core.SourceSuffix))] = source
					if dir != "" {
						sourceByDir[dir] = source
					}
				}
			case !e.IsDir() && isCover(e.Name()):
				stamp := ""
				if info, err := e.Info(); err == nil {
					stamp = "&v=" + strconv.FormatInt(info.ModTime().Unix(), 36)
				}
				u := "/library/cover?c=" + urlQueryEscape(rel) + stamp
				byName[coverSeries(e.Name())] = u
				// the root holds many series' files, so there only the name tells
				if dir != "" {
					byDir[dir] = u
				}
			}
		}
	}
	walk("", 2)
	for i := range series {
		s := &series[i]
		first := s.Chapters[0].Path
		find := func(byDir, byName map[string]string) string {
			for _, found := range []string{byDir[path.Dir(first)], byName[strings.ToLower(looseSeriesName(path.Base(first)))], byName[strings.ToLower(s.Name)]} {
				if found != "" {
					return found
				}
			}
			return ""
		}
		if cover := find(byDir, byName); cover != "" {
			s.Cover = cover
		}
		s.Source = find(sourceByDir, sourceByName)
	}
}

// saveMissingCover saves the loaded series' cover and link next to the chapters
// the library already has of it, for what was downloaded before they were
func (a *App) saveMissingCover() {
	defer func() { _ = recover() }()
	series := a.ctrl.Series()
	if series == nil {
		return
	}
	root := a.libraryRoot()
	lib, err := scanLibrary(root)
	if err != nil {
		return
	}
	name := strings.ToLower(core.SeriesFolderName(series.Title))
	for _, s := range lib.Series {
		first := s.Chapters[0].Path
		if strings.ToLower(s.Name) != name && strings.ToLower(looseSeriesName(path.Base(first))) != name {
			continue
		}
		dir := filepath.Dir(filepath.Join(root, filepath.FromSlash(first)))
		file, _ := core.SaveCover(series.Site, series.Title, dir, false)
		if s.Source == "" {
			_ = core.SaveSource(dir, series.Title, core.SourceURL(series.Site))
		}
		if file != "" || s.Source == "" {
			a.sink.Emit("library", nil)
		}
		return
	}
}

// serveCover serves /library/cover?c=<file>: covers only, inside the library
func (l *library) serveCover(w http.ResponseWriter, r *http.Request) {
	full, err := resolveInRoot(l.root(), r.URL.Query().Get("c"))
	if err != nil || !isCover(filepath.Base(full)) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", pageTypes[strings.ToLower(filepath.Ext(full))])
	w.Header().Set("Cache-Control", "max-age=3600")
	http.ServeFile(w, r, full)
}

// resolveInRoot turns a library path into a file path inside root, refusing
// anything that leaves it
func resolveInRoot(root, rel string) (string, error) {
	if rel == "" || strings.Contains(rel, "\x00") {
		return "", errors.New("no chapter")
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	r, err := filepath.Rel(root, full)
	if err != nil || r == "." || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("outside the library")
	}
	return full, nil
}

// pageSource is an opened chapter: its pages in reading order
type pageSource struct {
	zr    *zip.ReadCloser
	files []*zip.File
	dir   string
	names []string
	used  time.Time
}

func (p *pageSource) count() int {
	if p.zr != nil {
		return len(p.files)
	}
	return len(p.names)
}

func (p *pageSource) open(i int) (io.ReadCloser, string, int64, error) {
	if i < 0 || i >= p.count() {
		return nil, "", 0, os.ErrNotExist
	}
	if p.zr != nil {
		f := p.files[i]
		rc, err := f.Open()
		return rc, f.Name, int64(f.UncompressedSize64), err
	}
	full := filepath.Join(p.dir, p.names[i])
	f, err := os.Open(full)
	if err != nil {
		return nil, "", 0, err
	}
	info, _ := f.Stat()
	var size int64
	if info != nil {
		size = info.Size()
	}
	return f, p.names[i], size, nil
}

func (p *pageSource) close() {
	if p.zr != nil {
		p.zr.Close()
	}
}

// library opens chapters on demand and keeps the last few open, since a
// reader asks for every page of one chapter in a row
type library struct {
	root func() string

	mu      sync.Mutex
	sources map[string]*pageSource
}

const libraryOpenChapters = 4

func newLibrary(root func() string) *library {
	return &library{root: root, sources: map[string]*pageSource{}}
}

func (l *library) source(rel string) (*pageSource, error) {
	full, err := resolveInRoot(l.root(), rel)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if s := l.sources[full]; s != nil {
		s.used = time.Now()
		return s, nil
	}
	info, err := os.Stat(full)
	if err != nil {
		return nil, err
	}
	s := &pageSource{used: time.Now()}
	switch kind := chapterKind(full, info); kind {
	case "folder":
		entries, err := os.ReadDir(full)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() && isImage(e.Name()) && !isCover(e.Name()) && !isFillerFile(filepath.Join(full, e.Name())) {
				s.names = append(s.names, e.Name())
			}
		}
		sort.SliceStable(s.names, func(i, j int) bool { return naturalLess(s.names[i], s.names[j]) })
		s.dir = full
	case "cbz", "epub":
		zr, err := zip.OpenReader(full)
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if !f.FileInfo().IsDir() && isImage(f.Name) && !isFillerEntry(f) {
				s.files = append(s.files, f)
			}
		}
		// a bundle or a volume keeps each chapter in its folder, so the
		// whole path orders them
		sort.SliceStable(s.files, func(i, j int) bool { return naturalLess(s.files[i].Name, s.files[j].Name) })
		s.zr = zr
	default:
		return nil, fmt.Errorf("%s can't be read in the app", filepath.Base(full))
	}
	if len(l.sources) >= libraryOpenChapters {
		var oldest string
		for k, v := range l.sources {
			if oldest == "" || v.used.Before(l.sources[oldest].used) {
				oldest = k
			}
		}
		l.sources[oldest].close()
		delete(l.sources, oldest)
	}
	l.sources[full] = s
	return s, nil
}

// pages lists the URLs of a chapter's pages
func (l *library) pages(rel string) ([]string, error) {
	s, err := l.source(rel)
	if err != nil {
		return nil, err
	}
	urls := make([]string, s.count())
	for i := range urls {
		urls[i] = pageURL(rel, i)
	}
	return urls, nil
}

func (l *library) closeAll() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, s := range l.sources {
		s.close()
		delete(l.sources, k)
	}
}

// ServeHTTP serves /library/page?c=<chapter>&i=<index>
func (l *library) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/library/cover" {
		l.serveCover(w, r)
		return
	}
	if r.URL.Path != "/library/page" {
		http.NotFound(w, r)
		return
	}
	i, err := strconv.Atoi(r.URL.Query().Get("i"))
	if err != nil {
		http.Error(w, "bad page", http.StatusBadRequest)
		return
	}
	s, err := l.source(r.URL.Query().Get("c"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	l.mu.Lock()
	rc, name, size, err := s.open(i)
	l.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	defer rc.Close()
	ctype := pageTypes[strings.ToLower(path.Ext(name))]
	if ctype == "" {
		ctype = mime.TypeByExtension(strings.ToLower(path.Ext(name)))
	}
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "max-age=3600")
	if size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	io.Copy(w, rc)
}

// saveDir is the folder a series' files are saved in
func saveDir(s grabber.Settings, title string) string {
	switch {
	case s.SeriesDir != "":
		return s.SeriesDir
	case !s.SeriesFolder || title == "":
		return s.OutputDir
	}
	return core.SeriesDir(s.OutputDir, title)
}

// defaultLibraryDir is the library's folder until one is chosen: the download
// folder, or its parent when the download folder is a single series' own (an
// earlier run nested a folder of the same name in it)
func defaultLibraryDir(outputDir string) string {
	if info, err := os.Stat(filepath.Join(outputDir, filepath.Base(outputDir))); err == nil && info.IsDir() {
		return filepath.Dir(outputDir)
	}
	return outputDir
}

// libraryRoot is the library's folder, absolute
func (a *App) libraryRoot() string {
	dir := a.ctrl.Prefs().LibraryDir
	chosen := dir != ""
	if !chosen {
		dir = optionsOf(a.ctrl.Settings()).OutputDir
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if !chosen {
		dir = defaultLibraryDir(dir)
	}
	return dir
}

// ChooseLibraryFolder asks for the library's folder; "" means the picker was
// cancelled. Where downloads are saved doesn't change, so it's never refused.
func (a *App) ChooseLibraryFolder(title string) (string, error) {
	dir, err := a.sink.ChooseDirectory(title, existingDir(a.libraryRoot()))
	if err != nil || dir == "" {
		return "", err
	}
	a.lib.closeAll()
	a.ctrl.SetPrefs(func(p *PrefsDTO) { p.LibraryDir = dir })
	a.save()
	return dir, nil
}

// Library lists the series of the library's folder
func (a *App) Library() (LibraryDTO, error) {
	return scanLibrary(a.libraryRoot())
}

// LibraryPages lists the page URLs of a chapter of the library
func (a *App) LibraryPages(chapter string) ([]string, error) {
	return a.lib.pages(chapter)
}

// OpenSeriesFolder opens a series' folder of the library in the file manager
func (a *App) OpenSeriesFolder(chapter string) error {
	full, err := resolveInRoot(a.libraryRoot(), chapter)
	if err != nil {
		return err
	}
	return openInFileManager(filepath.Dir(full))
}

// LibraryClose closes the chapters the reader opened, so their files can be
// moved or deleted again (Windows locks an open file)
func (a *App) LibraryClose() {
	a.lib.closeAll()
}

// fillerPages are pages sites insert that hold nothing, by size and SHA-256,
// hidden from the reader in files downloaded before their grabber dropped
// them: truyenqq.com.vn's blank grey first page
var fillerPages = map[uint64]string{
	16778: "e03d15ce8f38528c5fa4aa0c8673428eab1cd936a3b7279cb81924aa595f3b02",
}

func isFiller(size uint64, open func() (io.ReadCloser, error)) bool {
	want, ok := fillerPages[size]
	if !ok {
		return false
	}
	rc, err := open()
	if err != nil {
		return false
	}
	defer rc.Close()
	h := sha256.New()
	if _, err := io.Copy(h, rc); err != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == want
}

func isFillerEntry(f *zip.File) bool {
	return isFiller(f.UncompressedSize64, f.Open)
}

func isFillerFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.Size() < 0 {
		return false
	}
	return isFiller(uint64(info.Size()), func() (io.ReadCloser, error) { return os.Open(path) })
}
