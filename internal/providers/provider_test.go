package providers

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

func TestProviderSelectionAndPublicURLValidation(t *testing.T) {
	if provider, err := ProviderForSource("mail_cloud", "https://example.test/source"); err != nil || provider != MailProvider {
		t.Fatalf("Mail provider = %q, err=%v", provider, err)
	}
	if provider, err := ProviderForSource("yandex_disk", "https://example.test/source"); err != nil || provider != YandexProvider {
		t.Fatalf("Yandex provider = %q, err=%v", provider, err)
	}
	if provider, err := ProviderForSource("unknown", "https://example.test/source"); err == nil || provider != "" {
		t.Fatalf("unknown provider = %q, err=%v", provider, err)
	}
	if provider, err := ProviderForSource("unknown", "fixture://local/"); err != nil || provider != FixtureProvider {
		t.Fatalf("fixture provider = %q, err=%v", provider, err)
	}
	for _, test := range []struct{ input, provider string }{
		{"https://disk.yandex.ru/d/share-token", "yandex_disk"},
		{"https://cloud.mail.ru/public/owner/token", "mail_cloud"},
	} {
		if got, err := ValidateSourceURL(test.input, false); err != nil || got != test.provider {
			t.Errorf("ValidateSourceURL(%q) = %q, %v", test.input, got, err)
		}
	}
	if got, err := ValidateSourceURL("fixture://local/", true); err != nil || got != "yandex_disk" {
		t.Fatalf("fixture validation = %q, %v", got, err)
	}
	for _, input := range []string{
		"http://disk.yandex.ru/d/token", "https://user@disk.yandex.ru/d/token",
		"https://disk.yandex.ru:444/d/token", "https://disk.yandex.ru/d/token?path=/article.pdf",
		"https://evil.example/d/token", "https://disk.yandex.ru/d/", "https://cloud.mail.ru/public/owner",
		"https://cloud.mail.ru/public/owner/token/article.pdf", "https://cloud.mail.ru/public/owner/token?download=1",
		"https://cloud.mail.ru/public/owner/token#fragment",
	} {
		if _, err := ValidateSourceURL(input, false); err == nil {
			t.Errorf("accepted unsupported public URL %q", input)
		}
	}
}

func TestYandexSourceParsingAndResourceMapping(t *testing.T) {
	share, err := parseYandexSource("https://disk.yandex.ru/d/share")
	if err != nil || share.publicURL != "https://disk.yandex.ru/d/share" || share.viewer {
		t.Fatalf("share source = %#v, err=%v", share, err)
	}
	viewer, err := parseYandexSource("https://disk.yandex.ru/d/share?path=%2Ffolder%2Farticle.pdf")
	if err != nil || viewer.publicURL != "https://disk.yandex.ru/d/share" || viewer.path != "/folder/article.pdf" || !viewer.viewer {
		t.Fatalf("viewer source = %#v, err=%v", viewer, err)
	}
	for _, input := range []string{
		"https://disk.yandex.ru:443/d/token", "https://disk.yandex.ru/d/extra/../token",
		"http://disk.yandex.ru/d/share", "https://user@disk.yandex.ru/d/share",
		"https://disk.yandex.ru:444/d/share", "https://disk.yandex.ru/d/share/extra",
		"https://disk.yandex.ru/d/", "https://disk.yandex.ru/d/share?path=/notes.txt",
		"https://disk.yandex.ru/d/share?path=/../article.pdf", "https://disk.yandex.ru/d/share?path=/article.pdf&extra=1",
		"https://disk.yandex.ru/d/share?download=1", "https://disk.yandex.ru/d/share?path=", "https://disk.yandex.ru/d/share#fragment",
	} {
		if _, err := parseYandexSource(input); err == nil {
			t.Errorf("accepted malformed Yandex URL %q", input)
		}
	}
	file, err := decodeYandexResource(`{"type":"file","path":"disk:/article.pdf","name":"article.pdf","size":12,"modified":"2026-11-01T00:00:00Z","md5":"abc","resource_id":"id-1","file":"https://storage.yandex.net/file"}`)
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := yandexPDFFromResource(file, *file.File, "https://disk.yandex.ru/d/share")
	if err != nil || pdf.Filename != "article.pdf" || pdf.Fingerprint != "abc" || pdf.ProviderID != "id-1" || !strings.Contains(pdf.PublicURL, "path=%2Farticle.pdf") {
		t.Fatalf("Yandex PDF = %#v, err=%v", pdf, err)
	}
	page, err := decodeYandexPage(`{"public_url":"https://disk.yandex.ru/d/token","_embedded":{"total":1,"items":[{"type":"file","path":"disk:/article.pdf","name":"article.pdf","size":12,"resource_id":"id-1"}]},"new_field":true}`)
	if err != nil || page.Embedded.Total != 1 || page.PublicURL == nil || len(page.Embedded.Items) != 1 {
		t.Fatalf("Yandex page = %#v, err=%v", page, err)
	}
	if _, err := decodeYandexPage(`{"_embedded":{"total":"many","items":[]}}`); err == nil {
		t.Fatal("malformed Yandex page was accepted")
	}
	if _, err := decodeYandexResource(`{"type":"file","name":"article.pdf"}`); err == nil {
		t.Fatal("resource missing path was accepted")
	}
	if _, err := decodeYandexDownload(`{"url":"https://example.org/file"}`); err == nil {
		t.Fatal("download response without href was accepted")
	}
}

func TestYandexRootPDFFilterAndOptionalMetadata(t *testing.T) {
	for _, test := range []struct {
		resource yandexResource
		want     bool
	}{
		{yandexResource{Kind: "file", Name: "article.PDF"}, true},
		{yandexResource{Kind: "dir", Name: "nested.pdf"}, false},
		{yandexResource{Kind: "file", Name: "notes.txt"}, false},
	} {
		if got := isYandexRootPDF(test.resource); got != test.want {
			t.Errorf("isYandexRootPDF(%#v) = %t, want %t", test.resource, got, test.want)
		}
	}
	file, err := decodeYandexResource(`{"type":"file","path":"disk:/article.pdf","name":"article.pdf","new_field":true}`)
	if err != nil || file.Size != nil || file.Modified != nil || file.MD5 != nil || file.ResourceID != nil {
		t.Fatalf("Yandex resource optional fields = %#v, err=%v", file, err)
	}
}

func decodeYandexResource(raw string) (yandexResource, error) {
	var value yandexResource
	err := json.Unmarshal([]byte(raw), &value)
	return value, err
}
func decodeYandexPage(raw string) (yandexResourcePage, error) {
	var value yandexResourcePage
	err := json.Unmarshal([]byte(raw), &value)
	return value, err
}
func decodeYandexDownload(raw string) (yandexDownloadResponse, error) {
	var value yandexDownloadResponse
	err := json.Unmarshal([]byte(raw), &value)
	return value, err
}

func TestMailSourceParsingSelectionAndPayloads(t *testing.T) {
	folder, err := parseMailSource("https://cloud.mail.ru/public/Ytr8/b4fynf4PP")
	if err != nil || folder.folderWeblink != "Ytr8/b4fynf4PP" || folder.single {
		t.Fatalf("Mail folder = %#v, err=%v", folder, err)
	}
	file, err := parseMailSource("https://cloud.mail.ru/public/Ytr8/b4fynf4PP/2026-11-06%20%5Bskladchik.org%5D.pdf")
	if err != nil || file.folderWeblink != "Ytr8/b4fynf4PP" || file.filename != "2026-11-06 [skladchik.org].pdf" || !file.single {
		t.Fatalf("Mail file = %#v, err=%v", file, err)
	}
	for _, input := range []string{
		"https://cloud.mail.ru:443/public/owner/token/article.pdf", "https://cloud.mail.ru/public/owner/token/extra/%2e%2e/article.pdf",
		"https://cloud.mail.ru/public/owner/token/./article.pdf", "https://cloud.mail.ru/public/Ytr8",
		"https://cloud.mail.ru/public/Ytr8/b4fynf4PP/notes.txt", "https://cloud.mail.ru/public/Ytr8/b4fynf4PP/a%2Fb.pdf",
		"https://cloud.mail.ru/public/Ytr8/b4fynf4PP/%2e%2e", "https://cloud.mail.ru/public/Ytr8/b4fynf4PP/extra/file.pdf",
		"http://cloud.mail.ru/public/a/b", "https://cloud.mail.ru/public/a/b?download=1",
		"https://cloud.mail.ru/public/a/b/file.pdf#x", "https://example.com/public/a/b/file.pdf",
	} {
		if _, err := parseMailSource(input); err == nil {
			t.Errorf("accepted malformed Mail URL %q", input)
		}
	}
	entries, err := decodeMailAPI[mailFolder](strings.NewReader(`{"body":{"list":[{"type":"file","name":"article.pdf","weblink":"owner/article.pdf","size":25,"mtime":1793400000,"hash":"sha256"},{"type":"dir","name":"nested.pdf","weblink":"owner/nested"},{"type":"file","name":"notes.txt","weblink":"owner/notes.txt"}]},"request_id":"123"}`))
	if err != nil || len(entries.List) != 3 || !isMailRootPDF(entries.List[0]) || isMailRootPDF(entries.List[1]) || isMailRootPDF(entries.List[2]) {
		t.Fatalf("Mail folder payload = %#v, err=%v", entries, err)
	}
	selected, err := selectMailFileEntry(entries.List, "owner", "article.pdf")
	if err != nil || selected.Name != "article.pdf" {
		t.Fatalf("selected file = %#v, err=%v", selected, err)
	}
	if _, err := selectMailFileEntry(entries.List, "owner", "missing.pdf"); err == nil {
		t.Fatal("missing file was selected")
	}
	dispatcher, err := decodeMailAPI[mailDispatcher](strings.NewReader(`{"body":{"weblink_get":[{"url":"https://download.example/base/"}]}}`))
	if err != nil || len(dispatcher.URLs) != 1 {
		t.Fatalf("dispatcher payload = %#v, err=%v", dispatcher, err)
	}
	if _, err := decodeMailAPI[mailFolder](strings.NewReader(`{"body":{}}`)); err == nil {
		t.Fatal("folder missing list was accepted")
	}
	if _, err := decodeMailAPI[mailDispatcher](strings.NewReader(`{"body":{}}`)); err == nil {
		t.Fatal("dispatcher missing URLs was accepted")
	}
	minimal, err := decodeMailAPI[mailFolder](strings.NewReader(`{"body":{"list":[{"type":"file","name":"x.pdf","weblink":"x"}],"next_cursor":"ignored"},"request_id":"123"}`))
	if err != nil || len(minimal.List) != 1 || minimal.List[0].Size != nil || minimal.List[0].MTime != nil || minimal.List[0].Hash != nil {
		t.Fatalf("Mail optional metadata = %#v, err=%v", minimal, err)
	}
	if got := encodeNonAlphanumeric("owner/file [a].pdf"); got != "owner%2Ffile%20%5Ba%5D%2Epdf" {
		t.Fatalf("encoded weblink = %q", got)
	}
	pdf := mailPDFFromEntry(entries.List[0], "https://download.example/base")
	if pdf.DownloadURL != "https://download.example/base/owner%2Farticle%2Epdf" || pdf.Fingerprint != "sha256" {
		t.Fatalf("Mail PDF = %#v", pdf)
	}
}

func TestLocalFixtureProviderListsFiltersAndChecksFingerprint(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "demo")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "a.PDF"), []byte("%PDF-fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "notes.txt"), []byte("ignore"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("E2E_FIXTURE_MODE", "true")
	t.Setenv("E2E_FIXTURE_DIR", root)
	files, err := listFixturePDFs("fixture://demo/")
	if err != nil || len(files) != 1 || files[0].Filename != "a.PDF" || len(files[0].Fingerprint) != 64 {
		t.Fatalf("fixture list = %#v, err=%v", files, err)
	}
	content, err := downloadFixture(files[0], 1024)
	if err != nil || string(content) != "%PDF-fixture" {
		t.Fatalf("fixture content = %q, err=%v", content, err)
	}
	if _, err := downloadFixture(files[0], 2); err == nil {
		t.Fatal("fixture over the limit was accepted")
	}
	if _, err := resolveFixtureSource("fixture://demo/a.PDF"); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveFixtureSource("fixture://demo/missing.pdf"); err == nil {
		t.Fatal("missing fixture URL was accepted")
	}
	if _, err := downloadFixture(RemotePDF{Filename: "../a.PDF", DownloadURL: files[0].DownloadURL}, 100); err == nil {
		t.Fatal("fixture traversal filename was accepted")
	}
	if err := os.WriteFile(filepath.Join(folder, "a.PDF"), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := downloadFixture(files[0], 1024); err == nil || !strings.Contains(err.Error(), "fixture changed after discovery in demo") {
		t.Fatalf("changed fixture error = %v", err)
	}
}

func TestUnsupportedProviderSourceAndProxyValues(t *testing.T) {
	if _, err := resolveYandexSource(context.Background(), "https://example.com/public/a/b", proxy.Direct()); err == nil {
		t.Fatal("unsupported Yandex URL was accepted")
	}
	if _, err := resolveMailSource(context.Background(), "https://example.com/public/a/b", proxy.Direct()); err == nil {
		t.Fatal("unsupported Mail URL was accepted")
	}
}
