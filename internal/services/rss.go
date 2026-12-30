package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/providers"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/publications"
	"github.com/kiberdruzhinnik/kpapers/internal/rss"
)

func RenderRSS(ctx context.Context, database *sql.DB, feedID, baseURL string, now time.Time, formatter rss.Formatter) (string, error) {
	result, err := rss.RenderAt(ctx, database, feedID, baseURL, now, formatter)
	if errors.Is(err, rss.ErrNotFound) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("%w: render RSS feed", ErrInternal)
	}
	return result, nil
}

func DownloadTarget(ctx context.Context, database *sql.DB, documentID string, publicOnly bool, runtime config.AppConfig) (*url.URL, error) {
	var target *publications.DownloadTarget
	var err error
	if publicOnly {
		target, err = publications.PublicDownloadTarget(ctx, database, documentID)
	} else {
		target, err = publications.ReviewDownloadTarget(ctx, database, documentID)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: load download target", ErrInternal)
	}
	if target == nil {
		return nil, ErrNotFound
	}
	effective, err := ResolveForFeed(ctx, database, target.FeedID, runtime)
	if err != nil {
		return nil, ErrUpstream
	}
	provider, err := providers.ProviderForSource(target.Provider, target.SourceURL)
	if err != nil {
		return nil, ErrUpstream
	}
	files, err := providers.ListRootPDFs(ctx, target.Provider, target.SourceURL, effective)
	if err != nil {
		return nil, ErrUpstream
	}
	var file *providers.RemotePDF
	for index := range files {
		if files[index].Path == target.SourcePath {
			file = &files[index]
			break
		}
	}
	if file == nil {
		return nil, ErrNotFound
	}
	if provider == providers.FixtureProvider {
		return fixturePublicURL(file.PublicURL)
	}
	downloadURL, err := url.Parse(file.DownloadURL)
	if err != nil {
		return nil, ErrUpstream
	}
	host, port, err := providers.ValidateDownloadURLShape(downloadURL)
	if err != nil {
		return nil, ErrUpstream
	}
	if _, err := providers.ResolvePublicAddresses(ctx, host, port); err != nil {
		return nil, ErrUpstream
	}
	return downloadURL, nil
}

func fixturePublicURL(raw string) (*url.URL, error) {
	publicURL, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(publicURL.Scheme, "https") || !strings.EqualFold(publicURL.Hostname(), "fixture.invalid") {
		return nil, ErrUpstream
	}
	return publicURL, nil
}
