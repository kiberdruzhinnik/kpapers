package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

const mailAPI = "https://cloud.mail.ru/api/v2"

type mailEntry struct {
	Kind    string
	Name    string
	Weblink string
	Size    *uint64
	MTime   *int64
	Hash    *string
}

func (entry *mailEntry) UnmarshalJSON(data []byte) error {
	var raw struct {
		Kind    *string `json:"type"`
		Name    *string `json:"name"`
		Weblink *string `json:"weblink"`
		Size    *uint64 `json:"size"`
		MTime   *int64  `json:"mtime"`
		Hash    *string `json:"hash"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.Kind == nil || raw.Name == nil || raw.Weblink == nil {
		return errors.New("Mail Cloud entry is missing required fields")
	}
	entry.Kind, entry.Name, entry.Weblink = *raw.Kind, *raw.Name, *raw.Weblink
	entry.Size, entry.MTime, entry.Hash = raw.Size, raw.MTime, raw.Hash
	return nil
}

type mailFolder struct{ List []mailEntry }

func (folder *mailFolder) UnmarshalJSON(data []byte) error {
	var raw struct {
		List *[]mailEntry `json:"list"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.List == nil {
		return errors.New("Mail Cloud folder is missing list")
	}
	folder.List = *raw.List
	return nil
}

type mailDispatcherURL struct{ URL string }

func (value *mailDispatcherURL) UnmarshalJSON(data []byte) error {
	var raw struct {
		URL *string `json:"url"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.URL == nil {
		return errors.New("Mail Cloud dispatcher URL is missing")
	}
	value.URL = *raw.URL
	return nil
}

type mailDispatcher struct{ URLs []mailDispatcherURL }

func (value *mailDispatcher) UnmarshalJSON(data []byte) error {
	var raw struct {
		URLs *[]mailDispatcherURL `json:"weblink_get"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.URLs == nil {
		return errors.New("Mail Cloud dispatcher is missing URLs")
	}
	value.URLs = *raw.URLs
	return nil
}

type mailSource struct {
	folderWeblink, filename string
	single                  bool
}

func parseMailSource(raw string) (mailSource, error) {
	if err := validateExtractorURL(raw, "cloud.mail.ru"); err != nil {
		return mailSource{}, err
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return mailSource{}, err
	}
	if !strings.EqualFold(parsed.Scheme, "https") || !strings.EqualFold(parsed.Hostname(), "cloud.mail.ru") || parsed.Port() != "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return mailSource{}, errors.New("unsupported Mail Cloud URL")
	}
	const prefix = "/public/"
	path := parsed.EscapedPath()
	if !strings.HasPrefix(path, prefix) {
		return mailSource{}, errors.New("invalid Mail Cloud public folder path")
	}
	segments := strings.Split(strings.TrimPrefix(path, prefix), "/")
	if len(segments) != 2 && len(segments) != 3 {
		return mailSource{}, errors.New("invalid Mail Cloud public folder path")
	}
	owner, err := decodeMailSegment(segments[0])
	if err != nil {
		return mailSource{}, err
	}
	token, err := decodeMailSegment(segments[1])
	if err != nil {
		return mailSource{}, err
	}
	folder := owner + "/" + token
	if len(segments) == 2 {
		return mailSource{folderWeblink: folder}, nil
	}
	filename, err := decodeMailSegment(segments[2])
	if err != nil {
		return mailSource{}, err
	}
	if !isPDFName(filename) {
		return mailSource{}, errors.New("Mail Cloud file link does not name a PDF file")
	}
	return mailSource{folderWeblink: folder, filename: filename, single: true}, nil
}

func decodeMailSegment(raw string) (string, error) {
	value, err := url.PathUnescape(raw)
	if err != nil || !utf8.ValidString(value) {
		return "", errors.New("invalid UTF-8 in Mail Cloud URL path")
	}
	if value == "" || value == "." || value == ".." || strings.ContainsAny(value, "/\\") {
		return "", errors.New("invalid Mail Cloud URL path segment")
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", errors.New("invalid Mail Cloud URL path segment")
		}
	}
	return value, nil
}

func selectMailFileEntry(entries []mailEntry, folderWeblink, filename string) (mailEntry, error) {
	expected := folderWeblink + "/" + filename
	for _, entry := range entries {
		if entry.Kind == "file" && entry.Weblink == expected && isPDFName(entry.Name) {
			return entry, nil
		}
	}
	return mailEntry{}, errors.New("Mail Cloud file link was not found as a PDF in the public folder")
}

func resolveMailSource(ctx context.Context, publicURL string, effective proxy.EffectiveProxy) (ResolvedProviderSource, error) {
	source, err := parseMailSource(publicURL)
	if err != nil {
		return ResolvedProviderSource{}, err
	}
	client, err := NewProviderHTTPClient("mail", 20*time.Second, effective)
	if err != nil {
		return ResolvedProviderSource{}, err
	}
	entries, base, err := fetchMailFolder(ctx, client, source.folderWeblink)
	if err != nil {
		return ResolvedProviderSource{}, err
	}
	if source.single {
		entry, err := selectMailFileEntry(entries, source.folderWeblink, source.filename)
		if err != nil {
			return ResolvedProviderSource{}, err
		}
		return ResolvedProviderSource{Provider: "mail_cloud", Kind: SinglePDFSource, Files: []RemotePDF{mailPDFFromEntry(entry, base)}}, nil
	}
	files := make([]RemotePDF, 0, len(entries))
	for _, entry := range entries {
		if isMailRootPDF(entry) {
			files = append(files, mailPDFFromEntry(entry, base))
		}
	}
	return ResolvedProviderSource{Provider: "mail_cloud", Kind: FolderSource, Files: files}, nil
}

func listMailRootPDFs(ctx context.Context, client *http.Client, publicURL string) ([]RemotePDF, error) {
	source, err := parseMailSource(publicURL)
	if err != nil {
		return nil, err
	}
	if source.single {
		return nil, errors.New("invalid Mail Cloud public folder path")
	}
	entries, base, err := fetchMailFolder(ctx, client, source.folderWeblink)
	if err != nil {
		return nil, err
	}
	files := make([]RemotePDF, 0, len(entries))
	for _, entry := range entries {
		if isMailRootPDF(entry) {
			files = append(files, mailPDFFromEntry(entry, base))
		}
	}
	return files, nil
}

func fetchMailFolder(ctx context.Context, client *http.Client, weblink string) ([]mailEntry, string, error) {
	folderQuery := url.Values{"weblink": {weblink}, "folder": {"/"}}
	folderResponse, err := requestMailJSON[mailFolder](ctx, client, mailAPI+"/folder", folderQuery)
	if err != nil {
		return nil, "", err
	}
	dispatcher, err := requestMailJSON[mailDispatcher](ctx, client, mailAPI+"/dispatcher", nil)
	if err != nil {
		return nil, "", err
	}
	if len(dispatcher.URLs) == 0 {
		return nil, "", errors.New("Mail Cloud returned no download dispatcher")
	}
	return folderResponse.List, strings.TrimRight(dispatcher.URLs[0].URL, "/"), nil
}

func isMailRootPDF(entry mailEntry) bool { return entry.Kind == "file" && isPDFName(entry.Name) }

func mailPDFFromEntry(entry mailEntry, base string) RemotePDF {
	encoded := encodeNonAlphanumeric(entry.Weblink)
	size := uint64(0)
	if entry.Size != nil {
		size = *entry.Size
	}
	fingerprint := fmt.Sprintf("%s:%d", entry.Name, size)
	if entry.Hash != nil {
		fingerprint = *entry.Hash
	}
	var modified *string
	if entry.MTime != nil {
		value := fmt.Sprintf("%d", *entry.MTime)
		modified = &value
	}
	return RemotePDF{ProviderID: entry.Weblink, Path: entry.Weblink, Filename: entry.Name, Size: size, Modified: modified, Fingerprint: fingerprint, DownloadURL: base + "/" + encoded, PublicURL: entry.Weblink}
}

func encodeNonAlphanumeric(value string) string {
	const upperHex = "0123456789ABCDEF"
	var encoded strings.Builder
	for _, value := range []byte(value) {
		if value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z' || value >= '0' && value <= '9' {
			encoded.WriteByte(value)
		} else {
			encoded.WriteByte('%')
			encoded.WriteByte(upperHex[value>>4])
			encoded.WriteByte(upperHex[value&15])
		}
	}
	return encoded.String()
}

func downloadMailPDF(ctx context.Context, file RemotePDF, maximum uint64, effective proxy.EffectiveProxy) ([]byte, error) {
	if file.Size > maximum {
		return nil, errors.New("file exceeds configured size limit")
	}
	return DownloadFromURL(ctx, file.DownloadURL, maximum, effective)
}

func decodeMailAPI[T any](reader io.Reader) (T, error) {
	var value T
	var outer struct {
		Body json.RawMessage `json:"body"`
	}
	if err := json.NewDecoder(reader).Decode(&outer); err != nil {
		return value, err
	}
	if len(outer.Body) == 0 || string(outer.Body) == "null" {
		return value, errors.New("Mail Cloud response is missing body")
	}
	if err := json.Unmarshal(outer.Body, &value); err != nil {
		return value, err
	}
	return value, nil
}

func requestMailJSON[T any](ctx context.Context, client *http.Client, endpoint string, query url.Values) (T, error) {
	var zero T
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return zero, err
	}
	parsed.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return zero, err
	}
	response, err := client.Do(request)
	if err != nil {
		return zero, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return zero, fmt.Errorf("provider server returned HTTP %d", response.StatusCode)
	}
	return decodeMailAPI[T](response.Body)
}
