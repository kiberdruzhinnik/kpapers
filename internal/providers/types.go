package providers

import (
	"errors"
	"net/url"
	"strings"
)

// RemotePDF describes a file discovered from a provider.
type RemotePDF struct {
	ProviderID  string  `json:"provider_id"`
	Path        string  `json:"path"`
	Filename    string  `json:"filename"`
	Size        uint64  `json:"size"`
	Modified    *string `json:"modified"`
	Fingerprint string  `json:"fingerprint"`
	DownloadURL string  `json:"download_url"`
	PublicURL   string  `json:"public_url"`
}

type SourceKind string

const (
	FolderSource    SourceKind = "folder"
	SinglePDFSource SourceKind = "single_pdf"
)

// ResolvedProviderSource is the extracted view of a provider URL.
type ResolvedProviderSource struct {
	Provider string      `json:"provider"`
	Kind     SourceKind  `json:"kind"`
	Files    []RemotePDF `json:"files"`
}

// ValidateSourceURL checks supported public folder URLs and fixture links.
func ValidateSourceURL(raw string, fixtureMode bool) (string, error) {
	value, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("invalid URL")
	}
	if fixtureMode && strings.EqualFold(value.Scheme, "fixture") && value.Path == "/" && value.RawQuery == "" && !value.ForceQuery && value.Fragment == "" && strings.Contains(raw, "://") {
		host := value.Hostname()
		if validFixtureName(host) && value.User == nil && value.Port() == "" {
			return "yandex_disk", nil
		}
	}
	if !strings.EqualFold(value.Scheme, "https") || value.User != nil || value.RawQuery != "" || value.ForceQuery || value.Fragment != "" || (value.Port() != "" && value.Port() != "443") {
		return "", errors.New("public links must use HTTPS without credentials, ports, query, or fragment")
	}
	segments := pathSegments(value.EscapedPath())
	switch {
	case strings.EqualFold(value.Hostname(), "disk.yandex.ru") && len(segments) == 2 && segments[0] == "d" && segments[1] != "" && segments[1] != "." && segments[1] != "..":
		return "yandex_disk", nil
	case strings.EqualFold(value.Hostname(), "cloud.mail.ru") && len(segments) == 3 && segments[0] == "public" && segments[1] != "" && segments[2] != "" && segments[1] != "." && segments[1] != ".." && segments[2] != "." && segments[2] != "..":
		return "mail_cloud", nil
	default:
		return "", errors.New("URL is not a supported public folder link")
	}
}

func pathSegments(path string) []string {
	if !strings.HasPrefix(path, "/") {
		return nil
	}
	return strings.Split(strings.TrimPrefix(path, "/"), "/")
}

func validFixtureName(name string) bool {
	if name == "" {
		return false
	}
	for _, value := range []byte(name) {
		if !(value >= 'a' && value <= 'z') && !(value >= 'A' && value <= 'Z') && !(value >= '0' && value <= '9') && value != '-' && value != '_' {
			return false
		}
	}
	return true
}
