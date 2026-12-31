//go:build pdf_oxide_native && cgo

package pdf

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var strongSpanPattern = regexp.MustCompile(`<strong>(.*?)</strong>`)

func strongSpanContaining(html, needle string) string {
	for _, match := range strongSpanPattern.FindAllStringSubmatch(html, -1) {
		if strings.Contains(stripHTMLTags(match[1]), needle) {
			return match[1]
		}
	}
	return ""
}

func TestNativeDashHyphenAndStrokeBold(t *testing.T) {
	if err := Initialize(); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join("..", "..", "tests", "fixtures", "pdf-stroke-bold-join")

	t.Run("standalone dash after question mark keeps paragraphs and bold runs separate", func(t *testing.T) {
		content, err := os.ReadFile(filepath.Join(root, "20250529-mystic-age-safety-rules.pdf"))
		if err != nil {
			t.Fatal(err)
		}
		extracted, err := ExtractPDF(content, 50*1024*1024)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(extracted.HTML, "<em>— Мир может быть непознаваем, но быть при этом вполне материален?-</em></p>") {
			t.Errorf("italic dash line was not closed in its own paragraph: %s", snippetAround(extracted.HTML, "материален?"))
		}
		if !strings.Contains(extracted.HTML, "<p>но, если будем интеллектуально последовательны") {
			t.Errorf("follow-up line did not start its own paragraph: %s", snippetAround(extracted.HTML, "но, если будем"))
		}
		for name, body := range map[string]string{"HTML": extracted.HTML, "Markdown": extracted.Markdown, "FullText": extracted.FullText} {
			if strings.Contains(body, "материален?-но") || strings.Contains(body, "материален?но") {
				t.Errorf("%s glued words across dash boundary", name)
			}
		}
		if strongSpanContaining(extracted.HTML, "что такое материя-то — мы уж точно познали") == "" {
			t.Errorf("fill-and-stroke bold prefix missing from HTML: %s", snippetAround(extracted.HTML, "что такое материя-то"))
		}
		if !strings.Contains(extracted.Markdown, "**что такое материя-то — мы уж точно познали**") {
			t.Errorf("bold prefix missing from Markdown: %s", snippetAround(extracted.Markdown, "что такое материя-то"))
		}
		if strings.Contains(extracted.Markdown, "?-_но") {
			t.Errorf("Markdown contains broken closing underscore delimiter")
		}
	})

	t.Run("fill-and-stroke spans keep bold without losing numeric hyphen", func(t *testing.T) {
		content, err := os.ReadFile(filepath.Join(root, "20250518-labor-epoch-comparison.pdf"))
		if err != nil {
			t.Fatal(err)
		}
		extracted, err := ExtractPDF(content, 50*1024*1024)
		if err != nil {
			t.Fatal(err)
		}
		if strongSpanContaining(extracted.HTML, "свой нынешний труд с собственным трудом 30") == "" {
			t.Errorf("inline fill-and-stroke phrase missing bold in HTML: %s", snippetAround(extracted.HTML, "А как я могу сравнивать"))
		}
		if strings.Contains(extracted.HTML, "<strong>А как я могу сравнивать") {
			t.Errorf("regular lead-in run was incorrectly bolded")
		}
		if !strings.Contains(stripHTMLTags(extracted.HTML), "30-летней давности?") || strings.Contains(extracted.HTML, "30летней") {
			t.Errorf("HTML lost numeric hyphen")
		}
		for name, body := range map[string]string{"Markdown": extracted.Markdown, "FullText": extracted.FullText} {
			if !strings.Contains(body, "30-летней давности") || strings.Contains(body, "30летней") {
				t.Errorf("%s lost numeric hyphen", name)
			}
		}
		for _, needle := range []string{"цели этих усилий", "и правда отнимали"} {
			if strongSpanContaining(extracted.HTML, needle) == "" {
				t.Errorf("bold span %q missing from HTML", needle)
			}
		}
	})
}

func snippetAround(text, needle string) string {
	idx := strings.Index(text, needle)
	if idx < 0 {
		return "<not found>"
	}
	start := max(0, idx-120)
	end := min(len(text), idx+220)
	return text[start:end]
}
