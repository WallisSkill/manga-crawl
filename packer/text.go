// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"strings"
	"text/template"
	"time"
)

// FormatTXT is what raw output is for a text chapter (grabber.Chapter.Text)
const FormatTXT = "txt"

// TextChapter is a chapter of a novel: its heading and its paragraphs
type TextChapter struct {
	Label      string
	Paragraphs []string
}

// textChapters returns the chapters as text, nil unless all of them are
func textChapters(chapters []*DownloadedChapter) []TextChapter {
	var texts []TextChapter
	for _, c := range chapters {
		if c.Text == "" {
			return nil
		}
		label := c.TextTitle
		if label == "" {
			label = chapterLabel(c.Chapter)
		}
		texts = append(texts, TextChapter{Label: label, Paragraphs: strings.Split(c.Text, "\n\n")})
	}
	return texts
}

func createText(filename string, texts []TextChapter) (*os.File, error) {
	if len(texts) == 0 {
		return nil, errors.New("no text to pack")
	}
	return os.OpenFile(filename, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0666)
}

// SaveTXT writes the chapters into one UTF-8 text file
func SaveTXT(filename string, texts []TextChapter, progress func(page, progress int)) error {
	f, err := createText(filename, texts)
	if err != nil {
		return err
	}
	defer f.Close()
	for i, c := range texts {
		sep := ""
		if i > 0 {
			sep = "\n\n\n"
		}
		if _, err := fmt.Fprintf(f, "%s%s\n\n%s\n", sep, c.Label, strings.Join(c.Paragraphs, "\n\n")); err != nil {
			return err
		}
		progress(1, 0)
	}
	return nil
}

type textEPUBChapter struct {
	TextChapter
	Num string
}

type textEPUBBook struct {
	EPUBInfo
	UUID, Modified string
	Chapters       []textEPUBChapter
}

func textTemplate(name, body string) *template.Template {
	return template.Must(template.New(name).Funcs(epubFuncs).Parse(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + body))
}

var textOPFTemplate = textTemplate("opf", `<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="book-id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="book-id">urn:uuid:{{.UUID}}</dc:identifier>
    <dc:title>{{esc .Title}}</dc:title>
    <dc:language>und</dc:language>
    <meta property="dcterms:modified">{{.Modified}}</meta>
{{- if .Series}}
    <meta id="collection" property="belongs-to-collection">{{esc .Series}}</meta>
    <meta refines="#collection" property="collection-type">series</meta>
{{- if .Position}}
    <meta refines="#collection" property="group-position">{{esc .Position}}</meta>
{{- end}}
{{- end}}
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
{{- range .Chapters}}
    <item id="c{{.Num}}" href="text/{{.Num}}.xhtml" media-type="application/xhtml+xml"/>
{{- end}}
  </manifest>
  <spine>
{{- range .Chapters}}
    <itemref idref="c{{.Num}}"/>
{{- end}}
  </spine>
</package>
`)

var textNavTemplate = textTemplate("nav", `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<head><title>{{esc .Title}}</title></head>
<body>
<nav epub:type="toc"><ol>
{{- range .Chapters}}
<li><a href="text/{{.Num}}.xhtml">{{esc .Label}}</a></li>
{{- end}}
</ol></nav>
</body>
</html>
`)

var textChapterTemplate = textTemplate("chapter", `<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>{{esc .Label}}</title></head>
<body>
<h2>{{esc .Label}}</h2>
{{- range .Paragraphs}}
<p>{{esc .}}</p>
{{- end}}
</body>
</html>
`)

// ArchiveTextEPUB writes the chapters into a reflowable EPUB 3
func ArchiveTextEPUB(filename string, info EPUBInfo, texts []TextChapter, progress func(page, progress int)) error {
	f, err := createText(filename, texts)
	if err != nil {
		return err
	}
	defer f.Close()

	identity := info.Identity
	if identity == "" {
		identity = info.Title
	}
	book := textEPUBBook{
		EPUBInfo: info,
		UUID:     bookUUID(info.Series + "\x00" + identity),
		Modified: time.Now().UTC().Format("2006-01-02T15:04:05Z"),
	}
	for i, c := range texts {
		book.Chapters = append(book.Chapters, textEPUBChapter{c, fmt.Sprintf("%04d", i+1)})
	}

	w := zip.NewWriter(f)
	// the mimetype comes first and stored, as the format asks
	mw, err := w.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	if err != nil {
		return err
	}
	if _, err := mw.Write([]byte("application/epub+zip")); err != nil {
		return err
	}
	cw, err := w.Create("META-INF/container.xml")
	if err != nil {
		return err
	}
	if _, err := cw.Write([]byte(epubContainer)); err != nil {
		return err
	}
	write := func(name string, t *template.Template, data any) error {
		e, err := w.Create(name)
		if err != nil {
			return err
		}
		return t.Execute(e, data)
	}
	if err := write("OEBPS/content.opf", textOPFTemplate, book); err != nil {
		return err
	}
	if err := write("OEBPS/nav.xhtml", textNavTemplate, book); err != nil {
		return err
	}
	for _, c := range book.Chapters {
		if err := write("OEBPS/text/"+c.Num+".xhtml", textChapterTemplate, c); err != nil {
			return err
		}
		progress(1, 0)
	}
	return w.Close()
}
