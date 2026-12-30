package providers

import (
	"errors"
	"net/url"
	"strings"
	"unicode"
)

func validateExtractorURL(raw, expectedHost string) error {
	scheme, rest, found := strings.Cut(raw, "://")
	if !found {
		return errors.New("invalid provider URL authority or path")
	}
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	authority := rest[:end]
	suffix := rest[end:]
	path := suffix
	if at := strings.IndexAny(path, "?#"); at >= 0 {
		path = path[:at]
	}
	if !strings.EqualFold(scheme, "https") || !strings.EqualFold(authority, expectedHost) || strings.Contains(path, "\\") {
		return errors.New("invalid provider URL authority or path")
	}
	for _, r := range raw {
		if unicode.IsControl(r) {
			return errors.New("invalid provider URL authority or path")
		}
	}
	for _, segment := range strings.Split(path, "/") {
		decoded, err := url.PathUnescape(segment)
		if err != nil || decoded == "." || decoded == ".." {
			return errors.New("invalid provider URL authority or path")
		}
	}
	return nil
}

func isPDFName(name string) bool { return strings.HasSuffix(strings.ToLower(name), ".pdf") }
