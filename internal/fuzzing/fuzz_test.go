package fuzzing

import (
	"os"
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/auth"
	"github.com/kiberdruzhinnik/kpapers/internal/domain"
	"github.com/kiberdruzhinnik/kpapers/internal/providers"
	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
	"github.com/kiberdruzhinnik/kpapers/internal/services"
)

func FuzzUntrustedInputs(f *testing.F) {
	entries, err := os.ReadDir("../../fuzz/corpus/untrusted_inputs")
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if value, readErr := os.ReadFile("../../fuzz/corpus/untrusted_inputs/" + entry.Name()); readErr == nil {
				f.Add(string(value))
			}
		}
	}
	for _, seed := range []string{
		"https://disk.yandex.ru/d/token",
		"https://cloud.mail.ru/public/owner/token/article.pdf",
		"not a URL",
		"kpapers_session=broken",
		"<ol id=\"searchResultsList\"></ol>",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		if len(value) > 4096 {
			t.Skip()
		}
		_, _ = proxy.ParseProxyURL(value)
		_ = auth.ValidSessionCookie(value, []byte("tttttttttttttttttttttttttttttttt"), 1)
		_ = domain.PercentDecodeLossy(value)
		_, _ = providers.ValidateSourceURL(value, true)
		_, _ = services.ParseForumSearchPage(value, "https://hq017.skladchik.org", 2026)
	})
}
