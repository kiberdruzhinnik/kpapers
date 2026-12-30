// Package export assembles Markdown exports into deterministic ZIP archives.
package export

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories/feeds"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/months"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/publications"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/years"
)

type ScopeKind uint8

const (
	FeedScopeKind ScopeKind = iota
	YearScopeKind
	MonthScopeKind
)

type Scope struct {
	Kind    ScopeKind
	FeedID  string
	Year    int64
	MonthID string
}

func FeedScope(feedID string) Scope { return Scope{Kind: FeedScopeKind, FeedID: feedID} }

func YearScope(feedID string, year int64) Scope {
	return Scope{Kind: YearScopeKind, FeedID: feedID, Year: year}
}

func MonthScope(monthID string) Scope { return Scope{Kind: MonthScopeKind, MonthID: monthID} }

type Formatter interface {
	FilenameDisplayTitle(filename string) string
	NormalizeArticleHeadingHTML(html, filename string) string
	HTMLToMarkdown(html string) string
}

var ErrNotFound = errors.New("export scope not found")

func Assemble(ctx context.Context, database *sql.DB, scope Scope, formatter Formatter) (string, []byte, error) {
	if formatter == nil {
		return "", nil, errors.New("PDF formatter is unavailable")
	}
	feedName, year, month, err := scopeInfo(ctx, database, scope)
	if err != nil {
		return "", nil, err
	}
	var feedID *string
	var requestedYear *int64
	var monthID *string
	switch scope.Kind {
	case FeedScopeKind:
		feedID = &scope.FeedID
	case YearScopeKind:
		feedID, requestedYear = &scope.FeedID, &scope.Year
	case MonthScopeKind:
		monthID = &scope.MonthID
	default:
		return "", nil, errors.New("invalid export scope")
	}
	entries, err := publications.ExportEntries(ctx, database, feedID, requestedYear, monthID)
	if err != nil {
		return "", nil, err
	}
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	feedFolder := safeComponent(feedName)
	usedPaths := make(map[string]struct{})
	for _, entry := range entries {
		folder := fmt.Sprintf("%s/%d/%02d/", feedFolder, entry.Year, entry.Month)
		filename := uniqueMarkdownFilename(entry.Filename, folder, usedPaths)
		header := &zip.FileHeader{Name: folder + filename, Method: zip.Deflate, ModifiedDate: 0x0021}
		file, err := writer.CreateHeader(header)
		if err != nil {
			_ = writer.Close()
			return "", nil, errors.New("could not start ZIP entry")
		}
		title := escapeMarkdownTitle(formatter.FilenameDisplayTitle(entry.Filename))
		body := ""
		if strings.TrimSpace(entry.SanitizedHTML) == "" {
			body = "## " + title + "\n\n" + entry.ExtractedText
		} else {
			html := formatter.NormalizeArticleHeadingHTML(entry.SanitizedHTML, entry.Filename)
			body = formatter.HTMLToMarkdown(html)
		}
		if _, err := io.WriteString(file, body+"\n"); err != nil {
			_ = writer.Close()
			return "", nil, errors.New("could not write ZIP entry")
		}
	}
	if err := writer.Close(); err != nil {
		return "", nil, errors.New("could not finish ZIP archive")
	}
	name := downloadName(feedName, year, month)
	return name, buffer.Bytes(), nil
}

func scopeInfo(ctx context.Context, database *sql.DB, scope Scope) (string, *int64, *int64, error) {
	switch scope.Kind {
	case FeedScopeKind:
		name, err := feeds.ActiveDisplayName(ctx, database, scope.FeedID)
		if err != nil {
			return "", nil, nil, err
		}
		if name == nil {
			return "", nil, nil, ErrNotFound
		}
		return *name, nil, nil, nil
	case YearScopeKind:
		info, err := years.ActiveExportInfo(ctx, database, scope.FeedID, scope.Year)
		if err != nil {
			return "", nil, nil, err
		}
		if info == nil {
			return "", nil, nil, ErrNotFound
		}
		year := info.Year
		return info.FeedName, &year, nil, nil
	case MonthScopeKind:
		info, err := months.ActiveExportInfo(ctx, database, scope.MonthID)
		if err != nil {
			return "", nil, nil, err
		}
		if info == nil {
			return "", nil, nil, ErrNotFound
		}
		year, month := info.Year, info.Month
		return info.FeedName, &year, &month, nil
	default:
		return "", nil, nil, errors.New("invalid export scope")
	}
}

func safeComponent(value string) string {
	var sanitized strings.Builder
	for _, char := range value {
		switch {
		case unicode.IsLetter(char) || unicode.IsNumber(char) || char == '-' || char == '_' || char == '.':
			sanitized.WriteRune(char)
		case unicode.IsSpace(char):
			sanitized.WriteByte('-')
		default:
			sanitized.WriteByte('_')
		}
	}
	value = strings.Trim(sanitized.String(), ".-")
	if value == "" || value == "." || value == ".." {
		return "entry"
	}
	return value
}

func downloadComponent(value string) string {
	var sanitized strings.Builder
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' || char == '_' {
			sanitized.WriteRune(char)
		} else {
			sanitized.WriteByte('-')
		}
	}
	value = strings.Trim(sanitized.String(), "-")
	if value == "" {
		return "kpapers"
	}
	return value
}

func markdownTitle(filename string) string {
	if index := strings.LastIndexAny(filename, "/\\"); index >= 0 {
		filename = filename[index+1:]
	}
	if strings.HasSuffix(filename, ".pdf") {
		filename = strings.TrimSuffix(filename, ".pdf")
	} else if strings.HasSuffix(filename, ".PDF") {
		filename = strings.TrimSuffix(filename, ".PDF")
	}
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(filename)
}

func uniqueMarkdownFilename(filename, folder string, used map[string]struct{}) string {
	title := safeComponent(markdownTitle(filename))
	base := title + ".md"
	if _, exists := used[folder+base]; !exists {
		used[folder+base] = struct{}{}
		return base
	}
	for suffix := 2; ; suffix++ {
		candidate := fmt.Sprintf("%s-%d.md", title, suffix)
		if _, exists := used[folder+candidate]; !exists {
			used[folder+candidate] = struct{}{}
			return candidate
		}
	}
}

func escapeMarkdownTitle(value string) string {
	return strings.NewReplacer("\\", "\\\\", "#", "\\#", "[", "\\[", "]", "\\]").Replace(value)
}

func downloadName(feedName string, year, month *int64) string {
	name := downloadComponent(feedName)
	switch {
	case year == nil:
		return name + ".zip"
	case month == nil:
		return fmt.Sprintf("%s-%d.zip", name, *year)
	default:
		return fmt.Sprintf("%s-%d-%02d.zip", name, *year, *month)
	}
}
