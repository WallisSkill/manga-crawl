// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"

	"github.com/elboletaire/manga-downloader/grabber"
)

// SourceSuffix ends the name of the file that remembers where a series came
// from, so the library can look for its new chapters. Like a cover's, the name
// starts with the series', so it's still told when copied loose to a phone
const SourceSuffix = " - source.json"

type sourceFile struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// SourceURL is the URL a site was opened with, "" when it doesn't say
func SourceURL(site grabber.Site) string {
	if s, ok := site.(interface{ SourceURL() string }); ok {
		return s.SourceURL()
	}
	return ""
}

// SaveSource remembers in dir that the series came from source
func SaveSource(dir, title, source string) error {
	if u, err := url.Parse(source); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil
	}
	data, err := json.MarshalIndent(sourceFile{Title: title, URL: source}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, SeriesFolderName(title)+SourceSuffix), append(data, '\n'), 0o644)
}

// ReadSource returns the URL a source file remembers, "" when it holds none
func ReadSource(file string) string {
	var s sourceFile
	data, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(data, &s) != nil {
		return ""
	}
	if u, err := url.Parse(s.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return s.URL
}
