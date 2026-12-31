package services

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/feeds"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/settings"
)

var (
	ErrInvalidInput = errors.New("invalid input")
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrUpstream     = errors.New("upstream operation failed")
	ErrInternal     = errors.New("internal service error")
)

// ResolveForFeed applies feed, global, and environment proxy precedence using
// the persisted configuration for the selected feed.
func ResolveForFeed(ctx context.Context, database *sql.DB, feedID string, runtime config.AppConfig) (proxy.EffectiveProxy, error) {
	feedConfig, err := feeds.GetProxyConfig(ctx, database, feedID)
	if err != nil {
		return proxy.EffectiveProxy{}, err
	}
	if feedConfig == nil {
		return proxy.EffectiveProxy{}, errors.New("feed proxy configuration is unavailable")
	}
	globalURL, err := settings.Get(ctx, database, "proxy_url")
	if err != nil {
		return proxy.EffectiveProxy{}, errors.New("could not load global proxy configuration")
	}
	environmentURL, err := proxy.EnvironmentProxyURL(runtime.ProxyURL)
	if err != nil {
		return proxy.EffectiveProxy{}, err
	}
	return proxy.Resolve(feedConfig.Mode, feedConfig.URL, globalURL, environmentURL)
}
