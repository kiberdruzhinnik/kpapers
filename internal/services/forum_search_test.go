package services

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

func forumFixture(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "forum-search", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestParseForumSearchPageFixtureAndRussianMonths(t *testing.T) {
	page, err := ParseForumSearchPage(forumFixture(t, "results.html"), "https://forum.example", 2026)
	if err != nil {
		t.Fatal(err)
	}
	want := []ParsedThread{
		{Title: "Открыто Складчина «Зима» (декабрь 2026) [Автор]", Month: 12, CanonicalURL: "https://forum.example/threads/zima.101/"},
		{Title: "Складчина «Весна» — март 2026", Month: 3, CanonicalURL: "https://forum.example/threads/vesna.102/"},
		{Title: "Складчина «Два месяца» 9 декабря 2026 - 8 января 2027", Month: 12, CanonicalURL: "https://forum.example/threads/dva-mesyaca.103/"},
		{Title: "Складчина «Второй декабрь» (декабрь 2026)", Month: 12, CanonicalURL: "https://forum.example/threads/vtoroj-dekabr.104/"},
	}
	if !reflect.DeepEqual(page.Threads, want) {
		t.Fatalf("parsed threads = %#v, want %#v", page.Threads, want)
	}
	if page.Next != "https://forum.example/search/1/?page=2&q=test+2026&o=date" {
		t.Fatalf("next page = %q", page.Next)
	}

	previousYear, err := ParseForumSearchPage(forumFixture(t, "results.html"), "https://forum.example", 2025)
	if err != nil || len(previousYear.Threads) != 1 || previousYear.Threads[0].Month != 12 || previousYear.Threads[0].Title != "Складчина «Прошлый год» (декабрь 2025)" {
		t.Fatalf("previous year results = %#v, err=%v", previousYear.Threads, err)
	}
}

func TestParseForumSearchPageFindsEveryMonth(t *testing.T) {
	page, err := ParseForumSearchPage(forumFixture(t, "coffee-banker-2026.html"), forumOrigin, 2026)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Threads) != 12 {
		t.Fatalf("thread count = %d, want 12", len(page.Threads))
	}
	months := make(map[int64]bool)
	for _, thread := range page.Threads {
		months[thread.Month] = true
	}
	for month := int64(1); month <= 12; month++ {
		if !months[month] {
			t.Errorf("missing month %d", month)
		}
	}
	if page.Threads[0].CanonicalURL != "https://hq017.skladchik.org/threads/kofe-s-bankirom-dekabr-2026-ivan-danilov.529667/" {
		t.Fatalf("canonical URL = %q", page.Threads[0].CanonicalURL)
	}
}

func TestParseForumSearchPageEmptyMalformedEntitiesAndDuplicates(t *testing.T) {
	page, err := ParseForumSearchPage(forumFixture(t, "empty.html"), "https://forum.example", 2026)
	if err != nil || len(page.Threads) != 0 || page.Next != "" {
		t.Fatalf("empty results = %#v, err=%v", page, err)
	}
	if _, err := ParseForumSearchPage(forumFixture(t, "malformed.html"), "https://forum.example", 2026); err == nil {
		t.Fatal("malformed response was accepted")
	}
	html := `<ol class="searchResultsList">
<li id="post-1" class="searchResult post primaryContent"><h3 class="title"><a href="posts/1/">Пост &quot;без темы&quot;</a></h3></li>
<li id="thread-1" class="searchResult thread primaryContent"><h3 class="title"><a href="threads/one.1/?from=search"><em>Складчина</em> &amp; друзья (май 2026)</a></h3></li>
<li id="thread-2" class="searchResult thread primaryContent"><h3 class="title"><a href="threads/one.1/#reply">Складчина &amp; друзья (май 2026)</a></h3></li>
</ol>`
	page, err = ParseForumSearchPage(html, "https://forum.example", 2026)
	if err != nil || len(page.Threads) != 1 {
		t.Fatalf("deduplicated results = %#v, err=%v", page, err)
	}
	if page.Threads[0].Title != "Складчина & друзья (май 2026)" || page.Threads[0].Month != 5 || page.Threads[0].CanonicalURL != "https://forum.example/threads/one.1/" {
		t.Fatalf("parsed duplicate thread = %#v", page.Threads[0])
	}
}

func TestForumSearchFormBodyAndPaginatedHTTPRequests(t *testing.T) {
	wantBody := "keywords=%D1%81%D1%80%D0%B5%D0%B4%D1%81%D1%82%D0%B2%D0%BE+%D0%BD%D0%B5%D0%BC%D0%B0%D1%81%D1%81%D0%BE%D0%B2%D0%BE%D0%B9+%D0%B8%D0%BD%D1%84%D0%BE%D1%80%D0%BC%D0%B0%D1%86%D0%B8%D0%B8+2026&order=date&title_only=1"
	if got := forumSearchFormBody(" средство немассовой информации ", 2026); got != wantBody {
		t.Fatalf("form body = %q, want %q", got, wantBody)
	}
	pageOne := `<link rel="next" href="/search/1/?page=2"><ol class="searchResultsList"><li class="searchResult thread"><h3><a href="threads/one.1/?from=first">Первый (май 2026)</a></h3></li></ol>`
	pageTwo := `<ol class="searchResultsList"><li class="searchResult thread"><h3><a href="threads/one.1/?from=second">Дубль (май 2026)</a></h3></li><li class="searchResult thread"><h3><a href="threads/two.2/">Второй (июнь 2026)</a></h3></li></ol>`
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("User-Agent") != forumUserAgent {
			t.Errorf("User-Agent = %q", request.Header.Get("User-Agent"))
		}
		if request.Method == http.MethodPost {
			if request.URL.Path != "/search/search" || request.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
				t.Errorf("search request = %s %s, Content-Type %q", request.Method, request.URL.Path, request.Header.Get("Content-Type"))
			}
			body, err := io.ReadAll(request.Body)
			if err != nil || string(body) != "keywords=book+2026&order=date&title_only=1" {
				t.Errorf("search body = %q, err=%v", body, err)
			}
			_, _ = io.WriteString(writer, pageOne)
			return
		}
		if request.Method != http.MethodGet || request.URL.Path != "/search/1/" {
			t.Errorf("next request = %s %s", request.Method, request.URL)
		}
		_, _ = io.WriteString(writer, pageTwo)
	}))
	defer server.Close()
	client, err := forumHTTPClient(proxy.Direct())
	if err != nil {
		t.Fatal(err)
	}
	threads, err := fetchForumSearchAt(context.Background(), client, server.URL, "book", 2026, proxy.Direct())
	if err != nil {
		t.Fatal(err)
	}
	if len(threads) != 2 || threads[0].CanonicalURL != server.URL+"/threads/one.1/" || threads[1].Month != 6 {
		t.Fatalf("paginated threads = %#v", threads)
	}
}

func TestForumRedirectLimitAllowsFiveHops(t *testing.T) {
	client, err := forumHTTPClient(proxy.Direct())
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "https://hq017.skladchik.org/threads/x/", nil)
	if err := client.CheckRedirect(request, make([]*http.Request, 5)); err != nil {
		t.Fatalf("fifth redirect was stopped: %v", err)
	}
	if err := client.CheckRedirect(request, make([]*http.Request, 6)); err == nil {
		t.Fatal("sixth redirect was allowed")
	}
	if got := forumSearchFormBody("a*b~", 2026); got != "keywords=a*b%7E+2026&order=date&title_only=1" {
		t.Fatalf("form encoder special bytes = %q", got)
	}
}
