package services

import (
	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

// ResolveEffectiveProxy applies per-feed, global, and environment proxy
// settings in the same order used by refresh services. Direct feed mode always
// bypasses the lower-priority settings; inherit uses global, then environment.
func ResolveEffectiveProxy(mode string, feedURL, globalURL *string, environment config.EnvValue) (proxy.EffectiveProxy, error) {
	environmentURL, err := proxy.EnvironmentProxyURL(environment)
	if err != nil {
		return proxy.EffectiveProxy{}, err
	}
	return proxy.Resolve(mode, feedURL, globalURL, environmentURL)
}
