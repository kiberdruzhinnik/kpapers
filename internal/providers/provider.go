package providers

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

type Provider string

const (
	FixtureProvider Provider = "fixture"
	YandexProvider  Provider = "yandex_disk"
	MailProvider    Provider = "mail_cloud"
)

func ProviderFromKey(key string) (Provider, error) {
	switch key {
	case "yandex_disk":
		return YandexProvider, nil
	case "mail_cloud":
		return MailProvider, nil
	default:
		return "", errors.New("unsupported provider")
	}
}

func ProviderForSource(key, sourceURL string) (Provider, error) {
	if strings.HasPrefix(sourceURL, "fixture://") {
		return FixtureProvider, nil
	}
	return ProviderFromKey(key)
}

// ListRootPDFs lists direct PDF files from one provider source.
func ListRootPDFs(ctx context.Context, providerKey, sourceURL string, effective proxy.EffectiveProxy) ([]RemotePDF, error) {
	provider, err := ProviderForSource(providerKey, sourceURL)
	if err != nil {
		return nil, err
	}
	switch provider {
	case FixtureProvider:
		return listFixturePDFs(sourceURL)
	case YandexProvider:
		kind, err := ValidateSourceURL(sourceURL, false)
		if err != nil || kind != "yandex_disk" {
			return nil, errors.New("unsupported Yandex Disk URL")
		}
		client, err := NewProviderHTTPClient("yandex", 20*time.Second, effective)
		if err != nil {
			return nil, err
		}
		return listYandexRootPDFs(ctx, client, sourceURL)
	case MailProvider:
		client, err := NewProviderHTTPClient("mail", 20*time.Second, effective)
		if err != nil {
			return nil, err
		}
		return listMailRootPDFs(ctx, client, sourceURL)
	default:
		return nil, errors.New("unsupported provider")
	}
}

// DownloadExtractorPDF dispatches a previously discovered file to its provider.
func DownloadExtractorPDF(ctx context.Context, provider string, file RemotePDF, maximum uint64, effective proxy.EffectiveProxy) ([]byte, error) {
	selected := Provider(provider)
	if selected != FixtureProvider {
		var err error
		selected, err = ProviderFromKey(provider)
		if err != nil {
			return nil, err
		}
	}
	switch selected {
	case FixtureProvider:
		return downloadFixture(file, maximum)
	case YandexProvider:
		return downloadYandexPDF(ctx, file, maximum, effective)
	case MailProvider:
		return downloadMailPDF(ctx, file, maximum, effective)
	default:
		return nil, errors.New("unsupported provider")
	}
}

// ResolveExtractorSource accepts public folder links, provider file links, and
// enabled local fixture links.
func ResolveExtractorSource(ctx context.Context, sourceURL string, effective proxy.EffectiveProxy) (ResolvedProviderSource, error) {
	if strings.HasPrefix(sourceURL, "fixture:") {
		return resolveFixtureSource(sourceURL)
	}
	parsed, err := url.Parse(sourceURL)
	if err != nil {
		return ResolvedProviderSource{}, err
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "cloud.mail.ru":
		return resolveMailSource(ctx, sourceURL, effective)
	case "disk.yandex.ru":
		return resolveYandexSource(ctx, sourceURL, effective)
	default:
		return ResolvedProviderSource{}, errors.New("unsupported provider URL")
	}
}

func ValidateSourceURLRuntime(raw string) (string, error) {
	return ValidateSourceURL(raw, config.Runtime().E2EFixtureMode)
}
