package providers

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
)

func fixtureRoot() (string, error) {
	settings := config.Runtime()
	if !settings.E2EFixtureMode {
		return "", errors.New("local PDF fixtures are disabled")
	}
	if settings.E2EFixtureDir == nil {
		return "", errors.New("E2E_FIXTURE_DIR is not set")
	}
	return *settings.E2EFixtureDir, nil
}

func parseFixtureFolder(sourceURL string) (string, string, error) {
	parsed, err := url.Parse(sourceURL)
	if err != nil {
		return "", "", err
	}
	if parsed.Scheme != "fixture" || parsed.Path != "/" || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.User != nil || parsed.Port() != "" {
		return "", "", errors.New("invalid fixture folder URL")
	}
	name := parsed.Hostname()
	if !validFixtureName(name) {
		return "", "", errors.New("invalid fixture folder name")
	}
	root, err := fixtureRoot()
	if err != nil {
		return "", "", err
	}
	return filepath.Join(root, name), name, nil
}

func listFixturePDFs(sourceURL string) ([]RemotePDF, error) {
	directory, folderName, err := parseFixtureFolder(sourceURL)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	files := make([]RemotePDF, 0)
	for _, entry := range entries {
		name := entry.Name()
		if strings.ContainsAny(name, "/\\") || !isPDFName(name) {
			continue
		}
		path := filepath.Join(directory, name)
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		digest := sha256.Sum256(content)
		files = append(files, RemotePDF{
			ProviderID:  name,
			Path:        name,
			Filename:    name,
			Size:        uint64(info.Size()),
			Fingerprint: hex.EncodeToString(digest[:]),
			DownloadURL: "fixture://" + folderName + "/" + name,
			PublicURL:   "https://fixture.invalid/" + folderName + "/" + name,
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Filename < files[j].Filename })
	return files, nil
}

func downloadFixture(file RemotePDF, maximum uint64) ([]byte, error) {
	if strings.ContainsAny(file.Filename, "/\\") {
		return nil, errors.New("invalid fixture filename")
	}
	if !strings.HasPrefix(file.DownloadURL, "fixture://") {
		return nil, errors.New("invalid fixture download URL")
	}
	rest := strings.TrimPrefix(file.DownloadURL, "fixture://")
	folderName, _, hasPath := strings.Cut(rest, "/")
	if !hasPath || !validFixtureName(folderName) {
		return nil, errors.New("invalid fixture download URL")
	}
	directory, folderName, err := parseFixtureFolder("fixture://" + folderName + "/")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(directory, file.Filename)
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if uint64(info.Size()) > maximum {
		return nil, errors.New("fixture exceeds maximum PDF size")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(content)
	if hex.EncodeToString(digest[:]) != file.Fingerprint {
		return nil, fmt.Errorf("fixture changed after discovery in %s", folderName)
	}
	return content, nil
}

func resolveFixtureSource(sourceURL string) (ResolvedProviderSource, error) {
	parsed, err := url.Parse(sourceURL)
	if err != nil {
		return ResolvedProviderSource{}, err
	}
	if parsed.Scheme != "fixture" || parsed.User != nil || parsed.Port() != "" || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || !validFixtureName(parsed.Hostname()) {
		return ResolvedProviderSource{}, errors.New("invalid fixture URL")
	}
	path := parsed.EscapedPath()
	if path == "" || path == "/" {
		files, err := listFixturePDFs("fixture://" + parsed.Hostname() + "/")
		if err != nil {
			return ResolvedProviderSource{}, err
		}
		return ResolvedProviderSource{Provider: "fixture", Kind: FolderSource, Files: files}, nil
	}
	if !strings.HasPrefix(path, "/") || strings.Count(strings.TrimPrefix(path, "/"), "/") != 0 {
		return ResolvedProviderSource{}, errors.New("invalid fixture URL")
	}
	name, err := url.PathUnescape(strings.TrimPrefix(path, "/"))
	if err != nil || name == "" || strings.ContainsAny(name, "/\\") {
		return ResolvedProviderSource{}, errors.New("invalid fixture filename")
	}
	files, err := listFixturePDFs("fixture://" + parsed.Hostname() + "/")
	if err != nil {
		return ResolvedProviderSource{}, err
	}
	for _, file := range files {
		if file.Filename == name {
			return ResolvedProviderSource{Provider: "fixture", Kind: SinglePDFSource, Files: []RemotePDF{file}}, nil
		}
	}
	return ResolvedProviderSource{}, errors.New("fixture URL does not name a PDF in the folder")
}
