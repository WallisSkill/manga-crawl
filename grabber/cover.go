// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import "net/url"

// Coverer is implemented by sites whose series page shows the series' cover.
// CoverURL is called once the title was fetched, and gives "" without one.
type Coverer interface {
	CoverURL() string
}

// absoluteURL resolves an image's src against the page it's on, "" when it can't
func absoluteURL(page, src string) string {
	base, err := url.Parse(page)
	if err != nil || src == "" {
		return ""
	}
	ref, err := base.Parse(src)
	if err != nil || (ref.Scheme != "http" && ref.Scheme != "https") {
		return ""
	}
	return ref.String()
}
