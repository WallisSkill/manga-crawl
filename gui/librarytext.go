// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// LibraryTextDTO is one section of a novel's file: a chapter of it
type LibraryTextDTO struct {
	Title      string   `json:"title"`
	Paragraphs []string `json:"paragraphs"`
}

// maxTextEntry bounds one file read into memory for the text reader
const maxTextEntry = 32 << 20

// readText reads a novel's .txt or .epub as sections of plain paragraphs
func readText(full string) ([]LibraryTextDTO, error) {
	switch strings.ToLower(filepath.Ext(full)) {
	case ".txt":
		f, err := os.Open(full)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxTextEntry))
		if err != nil {
			return nil, err
		}
		return textSections(string(data)), nil
	case ".epub":
		return readEPUBText(full)
	}
	return nil, errors.New("not a text file")
}

// textSections splits a file packer.SaveTXT wrote: two blank lines between
// chapters, the first paragraph of each being its heading
func textSections(data string) []LibraryTextDTO {
	data = strings.ReplaceAll(strings.TrimPrefix(data, string(rune(0xFEFF))), "\r\n", "\n")
	var sections []LibraryTextDTO
	for _, part := range strings.Split(data, "\n\n\n") {
		var lines []string
		for _, line := range strings.Split(part, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				lines = append(lines, line)
			}
		}
		if len(lines) > 0 {
			sections = append(sections, LibraryTextDTO{Title: lines[0], Paragraphs: append([]string{}, lines[1:]...)})
		}
	}
	return sections
}

func readEntry(files map[string]*zip.File, name string) ([]byte, error) {
	f := files[name]
	if f == nil {
		return nil, os.ErrNotExist
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, maxTextEntry))
}

// readEPUBText reads the documents of an EPUB in its spine's order
func readEPUBText(full string) ([]LibraryTextDTO, error) {
	zr, err := zip.OpenReader(full)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}

	var container struct {
		Rootfiles []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	data, err := readEntry(files, "META-INF/container.xml")
	if err != nil {
		return nil, err
	}
	if err := xml.Unmarshal(data, &container); err != nil {
		return nil, err
	}
	if len(container.Rootfiles) == 0 {
		return nil, errors.New("the EPUB names no package file")
	}
	opfPath := container.Rootfiles[0].Path
	var opf struct {
		Items []struct {
			ID   string `xml:"id,attr"`
			Href string `xml:"href,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"spine>itemref"`
	}
	if data, err = readEntry(files, opfPath); err != nil {
		return nil, err
	}
	if err := xml.Unmarshal(data, &opf); err != nil {
		return nil, err
	}
	hrefs := map[string]string{}
	for _, item := range opf.Items {
		hrefs[item.ID] = item.Href
	}
	var sections []LibraryTextDTO
	for _, ref := range opf.Spine {
		href, err := url.PathUnescape(hrefs[ref.IDRef])
		if err != nil || href == "" {
			continue
		}
		doc, err := readEntry(files, path.Join(path.Dir(opfPath), href))
		if err != nil {
			continue
		}
		if s := xhtmlText(doc); s.Title != "" || len(s.Paragraphs) > 0 {
			sections = append(sections, s)
		}
	}
	return sections, nil
}

var xhtmlBlocks = map[string]bool{"p": true, "div": true, "li": true, "br": true, "blockquote": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true}

// xhtmlText reads the body's text, one paragraph per block; a heading that
// comes before any paragraph is the section's title. Only text leaves here,
// never markup, so nothing in the file runs in the window
func xhtmlText(doc []byte) LibraryTextDTO {
	d := xml.NewDecoder(strings.NewReader(string(doc)))
	d.Strict = false
	d.AutoClose = xml.HTMLAutoClose
	d.Entity = xml.HTMLEntity
	s := LibraryTextDTO{Paragraphs: []string{}}
	var buf strings.Builder
	body, skip, heading := false, 0, false
	flush := func() {
		text := strings.Join(strings.Fields(buf.String()), " ")
		buf.Reset()
		switch {
		case text == "":
		case heading && s.Title == "" && len(s.Paragraphs) == 0:
			s.Title = text
		default:
			s.Paragraphs = append(s.Paragraphs, text)
		}
	}
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			switch {
			case name == "body":
				body = true
			case name == "script" || name == "style":
				skip++
			case xhtmlBlocks[name]:
				flush()
				heading = len(name) == 2 && name[0] == 'h'
			}
		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			switch {
			case name == "script" || name == "style":
				skip--
			case xhtmlBlocks[name]:
				flush()
				heading = false
			}
		case xml.CharData:
			if body && skip == 0 {
				buf.Write(t)
			}
		}
	}
	flush()
	return s
}

// LibraryText reads a novel's file of the library as plain text
func (a *App) LibraryText(chapter string) ([]LibraryTextDTO, error) {
	full, err := resolveInRoot(a.libraryRoot(), chapter)
	if err != nil {
		return nil, err
	}
	return readText(full)
}
