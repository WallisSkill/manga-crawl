// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/http"
	"github.com/elboletaire/manga-downloader/packer/imgfmt"
)

// CoverSuffix ends a cover's file name, before its extension. The name starts
// with the series', so a cover copied loose next to its chapters is still told
const CoverSuffix = " - cover"

var coverExts = []string{"jpg", "png", "webp", "gif"}

// maxCover bounds a cover's download
const maxCover = 10 << 20

// SaveCover saves the cover the site shows on the series' page into dir, if the
// site gives one. One that's there already is kept, unless replace is set. It returns the file's path, ""
// when nothing was saved.
func SaveCover(site grabber.Site, title, dir string, replace bool) (string, error) {
	coverer, ok := site.(grabber.Coverer)
	if !ok {
		return "", nil
	}
	base := filepath.Join(dir, SeriesFolderName(title)+CoverSuffix)
	for _, ext := range coverExts {
		if _, err := os.Stat(base + "." + ext); err == nil && !replace {
			return "", nil
		}
	}
	coverURL := coverer.CoverURL()
	if coverURL == "" {
		return "", nil
	}
	body, err := http.Get(http.RequestParams{URL: coverURL, Referer: site.BaseUrl(), Accept: http.ImageAccept})
	if err != nil {
		return "", err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxCover))
	if err != nil {
		return "", err
	}
	format := imgfmt.Sniff(data)
	for _, ext := range coverExts {
		if format == ext {
			file := base + "." + ext
			if err := os.WriteFile(file, data, 0o644); err != nil {
				return "", err
			}
			// the old one, when it was of another format
			for _, other := range coverExts {
				if other != ext {
					_ = os.Remove(base + "." + other)
				}
			}
			return file, nil
		}
	}
	return "", errors.New("the cover isn't an image the library shows")
}
