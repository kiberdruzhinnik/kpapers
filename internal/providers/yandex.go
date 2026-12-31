package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

const yandexAPI = "https://cloud-api.yandex.net/v1/disk/public/resources"

type yandexResource struct {
	Kind       string
	Path       string
	Name       string
	Size       *uint64
	Modified   *string
	MD5        *string
	ResourceID *string
	File       *string
}

func (resource *yandexResource) UnmarshalJSON(data []byte) error {
	var raw struct {
		Kind       *string `json:"type"`
		Path       *string `json:"path"`
		Name       *string `json:"name"`
		Size       *uint64 `json:"size"`
		Modified   *string `json:"modified"`
		MD5        *string `json:"md5"`
		ResourceID *string `json:"resource_id"`
		File       *string `json:"file"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.Kind == nil || raw.Path == nil || raw.Name == nil {
		return errors.New("Yandex resource is missing required fields")
	}
	resource.Kind, resource.Path, resource.Name = *raw.Kind, *raw.Path, *raw.Name
	resource.Size, resource.Modified, resource.MD5, resource.ResourceID, resource.File = raw.Size, raw.Modified, raw.MD5, raw.ResourceID, raw.File
	return nil
}

type yandexEmbedded struct {
	Total uint64
	Items []yandexResource
}

type yandexResourcePage struct {
	PublicURL *string
	Embedded  yandexEmbedded
}

func (page *yandexResourcePage) UnmarshalJSON(data []byte) error {
	var raw struct {
		PublicURL *string `json:"public_url"`
		Embedded  *struct {
			Total *uint64           `json:"total"`
			Items *[]yandexResource `json:"items"`
		} `json:"_embedded"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.Embedded == nil || raw.Embedded.Total == nil || raw.Embedded.Items == nil {
		return errors.New("Yandex resource page is missing required fields")
	}
	page.PublicURL = raw.PublicURL
	page.Embedded = yandexEmbedded{Total: *raw.Embedded.Total, Items: *raw.Embedded.Items}
	return nil
}

type yandexDownloadResponse struct{ Href string }

func (response *yandexDownloadResponse) UnmarshalJSON(data []byte) error {
	var raw struct {
		Href *string `json:"href"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.Href == nil {
		return errors.New("Yandex download response is missing href")
	}
	response.Href = *raw.Href
	return nil
}

type yandexSource struct {
	publicURL, path string
	viewer          bool
}

func parseYandexSource(raw string) (yandexSource, error) {
	if err := validateExtractorURL(raw, "disk.yandex.ru"); err != nil {
		return yandexSource{}, err
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return yandexSource{}, err
	}
	if !strings.EqualFold(parsed.Scheme, "https") || !strings.EqualFold(parsed.Hostname(), "disk.yandex.ru") || parsed.Port() != "" || parsed.User != nil || parsed.Fragment != "" {
		return yandexSource{}, errors.New("unsupported Yandex Disk URL")
	}
	segments := pathSegments(parsed.EscapedPath())
	if len(segments) != 2 || segments[0] != "d" || segments[1] == "" || segments[1] == "." || segments[1] == ".." {
		return yandexSource{}, errors.New("invalid Yandex Disk public link path")
	}
	if parsed.RawQuery == "" && !parsed.ForceQuery {
		return yandexSource{publicURL: raw}, nil
	}
	pairs, err := url.ParseQuery(parsed.RawQuery)
	if err != nil || len(pairs) != 1 || len(pairs["path"]) != 1 {
		return yandexSource{}, errors.New("unsupported Yandex Disk URL query")
	}
	path := pairs.Get("path")
	if err := validateYandexViewerPath(path); err != nil {
		return yandexSource{}, err
	}
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	return yandexSource{publicURL: parsed.String(), path: path, viewer: true}, nil
}

func validateYandexViewerPath(path string) error {
	if !strings.HasPrefix(path, "/") || !isPDFName(path) || strings.Contains(path, "\\") {
		return errors.New("Yandex Disk file link does not name a PDF file")
	}
	for _, r := range path {
		if unicode.IsControl(r) {
			return errors.New("Yandex Disk file link does not name a PDF file")
		}
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return errors.New("Yandex Disk file link does not name a PDF file")
		}
	}
	return nil
}

func resolveYandexSource(ctx context.Context, publicURL string, effective proxy.EffectiveProxy) (ResolvedProviderSource, error) {
	source, err := parseYandexSource(publicURL)
	if err != nil {
		return ResolvedProviderSource{}, err
	}
	client, err := NewProviderHTTPClient("yandex", 20*time.Second, effective)
	if err != nil {
		return ResolvedProviderSource{}, err
	}
	if source.viewer {
		query := url.Values{"public_key": {source.publicURL}, "path": {source.path}}
		resource, err := requestJSON[yandexResource](ctx, client, yandexAPI, query)
		if err != nil {
			return ResolvedProviderSource{}, err
		}
		fileURL, err := yandexResourceDownloadURL(ctx, client, source.publicURL, resource)
		if err != nil {
			return ResolvedProviderSource{}, err
		}
		pdf, err := yandexPDFFromResource(resource, fileURL, source.publicURL)
		if err != nil {
			return ResolvedProviderSource{}, err
		}
		return ResolvedProviderSource{Provider: "yandex_disk", Kind: SinglePDFSource, Files: []RemotePDF{pdf}}, nil
	}
	root, err := requestJSON[yandexResource](ctx, client, yandexAPI, url.Values{"public_key": {source.publicURL}})
	if err != nil {
		return ResolvedProviderSource{}, err
	}
	switch root.Kind {
	case "dir":
		files, err := listYandexRootPDFs(ctx, client, source.publicURL)
		if err != nil {
			return ResolvedProviderSource{}, err
		}
		return ResolvedProviderSource{Provider: "yandex_disk", Kind: FolderSource, Files: files}, nil
	case "file":
		fileURL, err := yandexResourceDownloadURL(ctx, client, source.publicURL, root)
		if err != nil {
			return ResolvedProviderSource{}, err
		}
		pdf, err := yandexPDFFromResource(root, fileURL, source.publicURL)
		if err != nil {
			return ResolvedProviderSource{}, err
		}
		return ResolvedProviderSource{Provider: "yandex_disk", Kind: SinglePDFSource, Files: []RemotePDF{pdf}}, nil
	default:
		return ResolvedProviderSource{}, errors.New("Yandex Disk link does not resolve to a supported file or folder")
	}
}

func listYandexRootPDFs(ctx context.Context, client *http.Client, publicURL string) ([]RemotePDF, error) {
	var files []RemotePDF
	var offset uint64
	for {
		query := url.Values{"public_key": {publicURL}, "path": {"/"}, "limit": {"100"}, "offset": {strconv.FormatUint(offset, 10)}}
		page, err := requestJSON[yandexResourcePage](ctx, client, yandexAPI, query)
		if err != nil {
			return nil, err
		}
		count := uint64(len(page.Embedded.Items))
		for _, item := range page.Embedded.Items {
			if !isYandexRootPDF(item) {
				continue
			}
			fileURL, err := yandexResourceDownloadURL(ctx, client, publicURL, item)
			if err != nil {
				return nil, err
			}
			pdf, err := yandexPDFFromResource(item, fileURL, publicURL)
			if err != nil {
				return nil, err
			}
			files = append(files, pdf)
		}
		offset += count
		if count == 0 || offset >= page.Embedded.Total {
			return files, nil
		}
	}
}

func isYandexRootPDF(resource yandexResource) bool {
	return resource.Kind == "file" && isPDFName(resource.Name)
}

func yandexResourceDownloadURL(ctx context.Context, client *http.Client, publicURL string, resource yandexResource) (string, error) {
	if resource.File != nil {
		return *resource.File, nil
	}
	query := url.Values{"public_key": {publicURL}, "path": {resource.Path}}
	response, err := requestJSON[yandexDownloadResponse](ctx, client, yandexAPI+"/download", query)
	if err != nil {
		return "", err
	}
	return response.Href, nil
}

func yandexPDFFromResource(resource yandexResource, fileURL, publicURL string) (RemotePDF, error) {
	if resource.Kind != "file" || !isPDFName(resource.Name) || resource.Path == "" {
		return RemotePDF{}, errors.New("Yandex Disk file link does not name a PDF file")
	}
	public, err := url.Parse(publicURL)
	if err != nil {
		return RemotePDF{}, err
	}
	publicPath := strings.TrimPrefix(resource.Path, "disk:")
	query := public.Query()
	query.Set("path", publicPath)
	public.RawQuery = query.Encode()
	providerID := resource.Path
	if resource.ResourceID != nil {
		providerID = *resource.ResourceID
	}
	fingerprint := ""
	if resource.MD5 != nil {
		fingerprint = *resource.MD5
	} else if resource.ResourceID != nil {
		fingerprint = *resource.ResourceID
	}
	size := uint64(0)
	if resource.Size != nil {
		size = *resource.Size
	}
	return RemotePDF{ProviderID: providerID, Path: resource.Path, Filename: resource.Name, Size: size, Modified: resource.Modified, Fingerprint: fingerprint, DownloadURL: fileURL, PublicURL: public.String()}, nil
}

func downloadYandexPDF(ctx context.Context, file RemotePDF, maximum uint64, effective proxy.EffectiveProxy) ([]byte, error) {
	if file.Size > maximum {
		return nil, errors.New("file exceeds configured size limit")
	}
	return DownloadFromURL(ctx, file.DownloadURL, maximum, effective)
}

func requestJSON[T any](ctx context.Context, client *http.Client, endpoint string, query url.Values) (T, error) {
	var value T
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return value, err
	}
	parsed.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return value, err
	}
	response, err := client.Do(request)
	if err != nil {
		return value, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return value, fmt.Errorf("provider server returned HTTP %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(&value); err != nil {
		return value, err
	}
	return value, nil
}
