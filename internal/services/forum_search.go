package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/providers"
	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

const (
	forumOrigin         = "https://hq017.skladchik.org"
	maxForumResultPages = 10
	forumRequestTimeout = 15 * time.Second
	forumUserAgent      = "kpapers-forum-search/0.1"
)

// ParsedThread is one public forum result whose title identifies a month in
// the requested year.
type ParsedThread struct {
	Title        string
	CanonicalURL string
	Month        int64
}

// SearchPage holds the parsed results and optional next-page link.
type SearchPage struct {
	Threads []ParsedThread
	Next    string
}

// FetchForumSearch fetches and parses all result pages for a title-only search.
func FetchForumSearch(ctx context.Context, term string, year int64, effective proxy.EffectiveProxy) ([]ParsedThread, error) {
	client, err := forumHTTPClient(effective)
	if err != nil {
		return nil, redactedForumError(effective, fmt.Sprintf("could not configure forum request: %v", err))
	}
	if path := forumFixturePath(); path != "" {
		body, err := os.ReadFile(path)
		if err != nil {
			return nil, redactedForumError(effective, fmt.Sprintf("could not read forum search fixture: %v", err))
		}
		return fetchForumPages(ctx, client, forumOrigin, year, string(body), effective)
	}
	if config.Runtime().E2EFixtureMode {
		return nil, errors.New("forum search fixture is not available")
	}
	return fetchForumSearchAt(ctx, client, forumOrigin, term, year, effective)
}

func forumHTTPClient(effective proxy.EffectiveProxy) (*http.Client, error) {
	client, err := providers.NewHTTPClient(forumRequestTimeout, effective)
	if err != nil {
		return nil, err
	}
	client.CheckRedirect = func(_ *http.Request, previous []*http.Request) error {
		if len(previous) > 5 {
			return errors.New("stopped after too many redirects")
		}
		return nil
	}
	return client, nil
}

func fetchForumSearchAt(ctx context.Context, client *http.Client, origin string, term string, year int64, effective proxy.EffectiveProxy) ([]ParsedThread, error) {
	endpoint, err := url.Parse(origin)
	if err != nil {
		return nil, errors.New("forum origin is invalid")
	}
	endpoint.Path = "/search/search"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), strings.NewReader(forumSearchFormBody(term, year)))
	if err != nil {
		return nil, redactedForumError(effective, fmt.Sprintf("forum search request failed: %v", err))
	}
	request.Header.Set("User-Agent", forumUserAgent)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := client.Do(request)
	if err != nil {
		return nil, redactedForumError(effective, fmt.Sprintf("forum search request failed: %v", err))
	}
	firstPage, err := readForumResponse(response, "forum search", effective)
	if err != nil {
		return nil, err
	}
	return fetchForumPages(ctx, client, origin, year, firstPage, effective)
}

func fetchForumPages(ctx context.Context, client *http.Client, origin string, year int64, firstPage string, effective proxy.EffectiveProxy) ([]ParsedThread, error) {
	page, err := ParseForumSearchPage(firstPage, origin, year)
	if err != nil {
		return nil, err
	}
	threads := make([]ParsedThread, 0, len(page.Threads))
	seen := make(map[string]struct{}, len(page.Threads))
	collectForumPage(&threads, seen, page.Threads)
	pages := 1
	for page.Next != "" {
		if pages >= maxForumResultPages {
			return nil, fmt.Errorf("forum search exceeded the %d-page result limit", maxForumResultPages)
		}
		pages++
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, page.Next, nil)
		if err != nil {
			return nil, redactedForumError(effective, fmt.Sprintf("forum results page request failed: %v", err))
		}
		request.Header.Set("User-Agent", forumUserAgent)
		response, err := client.Do(request)
		if err != nil {
			return nil, redactedForumError(effective, fmt.Sprintf("forum results page request failed: %v", err))
		}
		body, err := readForumResponse(response, "forum results page", effective)
		if err != nil {
			return nil, err
		}
		page, err = ParseForumSearchPage(body, origin, year)
		if err != nil {
			return nil, err
		}
		collectForumPage(&threads, seen, page.Threads)
	}
	return threads, nil
}

func readForumResponse(response *http.Response, label string, effective proxy.EffectiveProxy) (string, error) {
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("%s failed with status %d", label, response.StatusCode)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", redactedForumError(effective, fmt.Sprintf("%s response read failed: %v", label, err))
	}
	return string(body), nil
}

func redactedForumError(effective proxy.EffectiveProxy, message string) error {
	return errors.New(effective.RedactText(message))
}

func collectForumPage(threads *[]ParsedThread, seen map[string]struct{}, pageThreads []ParsedThread) {
	for _, thread := range pageThreads {
		if _, ok := seen[thread.CanonicalURL]; ok {
			continue
		}
		seen[thread.CanonicalURL] = struct{}{}
		*threads = append(*threads, thread)
	}
}

func forumSearchFormBody(term string, year int64) string {
	query := strings.TrimSpace(term) + " " + strconv.FormatInt(year, 10)
	return "keywords=" + encodeForumFormValue(query) + "&order=date&title_only=1"
}

func encodeForumFormValue(value string) string {
	const hex = "0123456789ABCDEF"
	var output strings.Builder
	for _, b := range []byte(value) {
		switch {
		case b == ' ':
			output.WriteByte('+')
		case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9', b == '*', b == '-', b == '.', b == '_':
			output.WriteByte(b)
		default:
			output.WriteByte('%')
			output.WriteByte(hex[b>>4])
			output.WriteByte(hex[b&15])
		}
	}
	return output.String()
}

func forumFixturePath() string {
	settings := config.Runtime()
	if !settings.E2EFixtureMode || settings.E2EFixtureDir == nil {
		return ""
	}
	path := filepath.Join(*settings.E2EFixtureDir, "forum-search.html")
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}

// ParseForumSearchPage parses the result list with the same title, month,
// duplicate-link, and pagination rules used by the Rust service.
func ParseForumSearchPage(body, origin string, year int64) (SearchPage, error) {
	marker := strings.Index(body, "searchResultsList")
	if marker < 0 {
		if strings.Contains(body, "Ничего не найдено") {
			return SearchPage{Threads: []ParsedThread{}}, nil
		}
		return SearchPage{}, errors.New("forum search response was not a results page")
	}
	listStart := strings.LastIndex(body[:marker], "<ol")
	if listStart < 0 {
		listStart = marker
	}
	listEndRelative := strings.Index(body[marker:], "</ol>")
	listEnd := len(body)
	if listEndRelative >= 0 {
		listEnd = marker + listEndRelative
	}
	list := body[listStart:listEnd]
	threads := make([]ParsedThread, 0)
	seen := make(map[string]struct{})
	for _, row := range forumThreadRows(list) {
		thread, ok := parseForumThreadRow(row, origin, year)
		if !ok {
			continue
		}
		if _, exists := seen[thread.CanonicalURL]; exists {
			continue
		}
		seen[thread.CanonicalURL] = struct{}{}
		threads = append(threads, thread)
	}
	return SearchPage{Threads: threads, Next: forumNextPageURL(body, origin)}, nil
}

func forumThreadRows(list string) []string {
	rows := make([]string, 0)
	for cursor := 0; cursor < len(list); {
		relative := strings.Index(list[cursor:], "<li")
		if relative < 0 {
			break
		}
		start := cursor + relative
		tagEndRelative := strings.IndexByte(list[start:], '>')
		if tagEndRelative < 0 {
			break
		}
		tagEnd := start + tagEndRelative
		if strings.Contains(list[start:tagEnd+1], "searchResult thread") {
			rowEndRelative := strings.Index(list[tagEnd:], "</li>")
			if rowEndRelative < 0 {
				break
			}
			rowEnd := tagEnd + rowEndRelative + len("</li>")
			rows = append(rows, list[start:rowEnd])
			cursor = rowEnd
		} else {
			cursor = tagEnd + 1
		}
	}
	return rows
}

func parseForumThreadRow(row, origin string, year int64) (ParsedThread, bool) {
	headingStart := strings.Index(row, "<h3")
	if headingStart < 0 {
		return ParsedThread{}, false
	}
	headingEndRelative := strings.Index(row[headingStart:], "</h3>")
	if headingEndRelative < 0 {
		return ParsedThread{}, false
	}
	heading := row[headingStart : headingStart+headingEndRelative]
	anchorStart := strings.Index(heading, "<a ")
	if anchorStart < 0 {
		return ParsedThread{}, false
	}
	anchorEndRelative := strings.IndexByte(heading[anchorStart:], '>')
	if anchorEndRelative < 0 {
		return ParsedThread{}, false
	}
	anchorEnd := anchorStart + anchorEndRelative
	href, ok := forumAttribute(heading[anchorStart:anchorEnd+1], "href")
	if !ok {
		return ParsedThread{}, false
	}
	title := stripForumTags(heading[anchorEnd+1:])
	if title == "" {
		return ParsedThread{}, false
	}
	month, ok := forumMonthFromTitle(title, year)
	if !ok {
		return ParsedThread{}, false
	}
	canonical, ok := canonicalForumThreadURL(origin, href)
	if !ok {
		return ParsedThread{}, false
	}
	return ParsedThread{Title: title, CanonicalURL: canonical, Month: month}, true
}

func forumNextPageURL(body, origin string) string {
	if start := strings.Index(body, "<link rel=\"next\""); start >= 0 {
		if relative := strings.IndexByte(body[start:], '>'); relative >= 0 {
			if href, ok := forumAttribute(body[start:start+relative+1], "href"); ok {
				if page := forumPageURL(origin, href); page != "" {
					return page
				}
			}
		}
	}
	marker := strings.Index(body, "pageNav-jump--next")
	if marker < 0 {
		return ""
	}
	start := strings.LastIndex(body[:marker], "<")
	if start < 0 {
		return ""
	}
	relative := strings.IndexByte(body[marker:], '>')
	if relative < 0 {
		return ""
	}
	if href, ok := forumAttribute(body[start:marker+relative+1], "href"); ok {
		return forumPageURL(origin, href)
	}
	return ""
}

func forumAttribute(tag, name string) (string, bool) {
	needle := name + `="`
	start := strings.Index(tag, needle)
	if start < 0 {
		return "", false
	}
	start += len(needle)
	endRelative := strings.IndexByte(tag[start:], '"')
	if endRelative < 0 {
		return "", false
	}
	return decodeForumHTML(tag[start : start+endRelative]), true
}

func forumPageURL(origin, href string) string {
	base, err := url.Parse(origin)
	if err != nil {
		return ""
	}
	reference, err := url.Parse(href)
	if err != nil {
		return ""
	}
	return base.ResolveReference(reference).String()
}

func canonicalForumThreadURL(origin, href string) (string, bool) {
	base, err := url.Parse(origin)
	if err != nil {
		return "", false
	}
	reference, err := url.Parse(href)
	if err != nil {
		return "", false
	}
	result := base.ResolveReference(reference)
	result.RawQuery = ""
	result.ForceQuery = false
	result.Fragment = ""
	return result.String(), true
}

func stripForumTags(fragment string) string {
	var output strings.Builder
	output.Grow(len(fragment))
	inTag := false
	for _, char := range fragment {
		switch char {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				output.WriteRune(char)
			}
		}
	}
	return strings.Join(strings.Fields(decodeForumHTML(output.String())), " ")
}

func decodeForumHTML(value string) string {
	var output strings.Builder
	output.Grow(len(value))
	for index := 0; index < len(value); {
		if value[index] != '&' {
			char, size := utf8.DecodeRuneInString(value[index:])
			output.WriteRune(char)
			index += size
			continue
		}
		endRelative := strings.IndexByte(value[index+1:], ';')
		if endRelative < 0 || endRelative > 10 {
			output.WriteByte('&')
			index++
			continue
		}
		end := index + 1 + endRelative
		entity := value[index+1 : end]
		decoded, ok := forumEntity(entity)
		if !ok {
			output.WriteByte('&')
			index++
			continue
		}
		output.WriteRune(decoded)
		index = end + 1
	}
	return output.String()
}

func forumEntity(entity string) (rune, bool) {
	switch entity {
	case "amp":
		return '&', true
	case "lt":
		return '<', true
	case "gt":
		return '>', true
	case "quot":
		return '"', true
	case "apos", "#039", "#39":
		return '\'', true
	case "nbsp":
		return ' ', true
	case "laquo":
		return '«', true
	case "raquo":
		return '»', true
	case "mdash":
		return '—', true
	case "ndash":
		return '–', true
	case "hellip":
		return '…', true
	case "lsquo":
		return '‘', true
	case "rsquo":
		return '’', true
	case "ldquo":
		return '“', true
	case "rdquo":
		return '”', true
	case "copy":
		return '©', true
	case "reg":
		return '®', true
	case "trade":
		return '™', true
	}
	var number uint64
	var err error
	switch {
	case strings.HasPrefix(entity, "#x"), strings.HasPrefix(entity, "#X"):
		number, err = strconv.ParseUint(entity[2:], 16, 32)
	case strings.HasPrefix(entity, "#"):
		number, err = strconv.ParseUint(entity[1:], 10, 32)
	default:
		return 0, false
	}
	if err != nil || !utf8.ValidRune(rune(number)) {
		return 0, false
	}
	return rune(number), true
}

func forumMonthFromTitle(title string, year int64) (int64, bool) {
	lower := strings.ToLower(title)
	tokens := make([]string, 0)
	var token strings.Builder
	flush := func() {
		if token.Len() > 0 {
			tokens = append(tokens, token.String())
			token.Reset()
		}
	}
	for _, char := range lower {
		if unicode.IsLetter(char) || unicode.IsNumber(char) {
			token.WriteRune(char)
		} else {
			flush()
		}
	}
	flush()
	yearToken := strconv.FormatInt(year, 10)
	for index, value := range tokens {
		month, ok := forumMonthForToken(value)
		if !ok {
			continue
		}
		start := index - 2
		if start < 0 {
			start = 0
		}
		end := index + 3
		if end > len(tokens) {
			end = len(tokens)
		}
		for _, nearby := range tokens[start:end] {
			if nearby == yearToken {
				return month, true
			}
		}
	}
	return 0, false
}

func forumMonthForToken(token string) (int64, bool) {
	switch {
	case strings.HasPrefix(token, "январ"):
		return 1, true
	case strings.HasPrefix(token, "феврал"):
		return 2, true
	case strings.HasPrefix(token, "март"):
		return 3, true
	case strings.HasPrefix(token, "апрел"):
		return 4, true
	case token == "май" || token == "мая" || token == "мае" || token == "маю" || token == "маем":
		return 5, true
	case strings.HasPrefix(token, "июн"):
		return 6, true
	case strings.HasPrefix(token, "июл"):
		return 7, true
	case strings.HasPrefix(token, "август"):
		return 8, true
	case strings.HasPrefix(token, "сентябр"):
		return 9, true
	case strings.HasPrefix(token, "октябр"):
		return 10, true
	case strings.HasPrefix(token, "ноябр"):
		return 11, true
	case strings.HasPrefix(token, "декабр"):
		return 12, true
	default:
		return 0, false
	}
}
