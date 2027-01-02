package pdf

import (
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"
)

func renderTestLine(text string, size, left, y float32) StyledLine {
	return StyledLine{Runs: []StyledRun{{Text: text}}, Size: size, Left: left, Right: left + float32(len([]rune(text)))*6, Y: y}
}

func TestNormalizeTextAndSafeHTML(t *testing.T) {
	input := "First <span>   wraps\r\nline & continues.\x00\uFFFD\n\nSecond\tparagraph."
	got := normalizeText(input)
	want := "First <span> wraps line & continues.\n\nSecond paragraph."
	if got != want {
		t.Fatalf("normalizeText() = %q, want %q", got, want)
	}
	if html := TextToSafeHTML(got); html != "<p>First &lt;span&gt; wraps line &amp; continues.</p>\n<p>Second paragraph.</p>" {
		t.Fatalf("TextToSafeHTML() = %q", html)
	}
}

func TestHTMLToMarkdownPreservesBlocksFormattingAndSafeImages(t *testing.T) {
	input := "<h1>Title &amp; intro</h1>\n<h2><strong>Section</strong></h2>\n<p><em>Soft</em> and **literal** &lt;script&gt;</p>\n<blockquote><p>Notice one</p>\n<p><strong>Notice two</strong></p></blockquote>"
	want := "## Title & intro\n\n## **Section**\n\n_Soft_ and \\*\\*literal\\*\\* \\<script\\>\n\n> Notice one\n>\n> **Notice two**"
	if got := HTMLToMarkdown(input); got != want {
		t.Fatalf("HTMLToMarkdown() = %q, want %q", got, want)
	}

	image, ok := inlineJPEGImageHTML("data:image/jpeg;base64,AQID", 1, 1)
	if !ok {
		t.Fatal("test JPEG markup was rejected")
	}
	got := HTMLToMarkdown("<p>Before</p>\n" + image + "\n<p>After</p>")
	if !(strings.Index(got, "Before") < strings.Index(got, image) && strings.Index(got, image) < strings.Index(got, "After")) {
		t.Fatalf("safe image order was not preserved: %s", got)
	}
	unsafe := HTMLToMarkdown("<p>Before</p>\n<img src=\"https://example.test/image.jpg\">\n<p>After</p>")
	if !strings.Contains(unsafe, `\<img src="https://`) || !strings.Contains(unsafe, "Before") || !strings.Contains(unsafe, "After") {
		t.Fatalf("unsafe image markup was not escaped: %s", unsafe)
	}
}

func TestNormalizeArticleHeadingHTMLRepairsHierarchy(t *testing.T) {
	got := NormalizeArticleHeadingHTML("<p>Lead</p>\n<h1>Article title</h1>\n<h1>Section title</h1>\n<h3>Nested section</h3>", "filename.pdf")
	want := "<h2>Article title</h2>\n<p>Lead</p>\n\n<h3>Section title</h3>\n<p><b>Nested section</b></p>"
	if got != want {
		t.Fatalf("normalized headings = %q, want %q", got, want)
	}

	got = NormalizeArticleHeadingHTML("<h3>Section</h3>\n<h2>Another section</h2>", "reference.pdf")
	want = "<h2>reference</h2>\n<h3>Section</h3>\n<h3>Another section</h3>"
	if got != want {
		t.Fatalf("filename title heading repair = %q, want %q", got, want)
	}

	got = NormalizeArticleHeadingHTML("<p><b>Methods</b></p>\n<p>Body text.</p>", "2026-12-04 [skladchik.org].pdf")
	want = "<h3><b>Methods</b></h3>\n<p>Body text.</p>"
	if got != want {
		t.Fatalf("SNMI section promotion = %q, want %q", got, want)
	}
}

func TestStyledRunsHTMLPreservesNestedStylesAndEscaping(t *testing.T) {
	runs := []StyledRun{
		{Text: "<bold>", Bold: true},
		{Text: "italic", Italic: true},
		{Text: "both", Bold: true, Italic: true},
		{Text: "plain & safe"},
	}
	want := "<strong>&lt;bold&gt;</strong><em>italic<strong>both</strong></em>plain &amp; safe"
	if got := styledRunsHTML(runs); got != want {
		t.Fatalf("styledRunsHTML() = %q, want %q", got, want)
	}
	coalesced := []StyledRun{{Text: "06.11.2026", Bold: true}, {Text: " "}, {Text: "12:12", Bold: true}}
	if got := styledRunsHTML(coalesced); got != "<strong>06.11.2026 12:12</strong>" {
		t.Fatalf("styled whitespace run = %q", got)
	}
}

func TestLinesAndImagesToHTMLKeepsArticleOrderAndQuoteImagesTogether(t *testing.T) {
	between := renderTestLine("Earlier", 12, 10, 200)
	later := renderTestLine("Later", 12, 10, 100)
	y := float32(150)
	imageHTML := `<img src="data:image/jpeg;base64,AQID" alt="" width="1" height="1" style="max-width:100%;height:auto">`
	html := LinesAndImagesToHTML([][]StyledLine{{between, later}}, [][]PositionedImage{{{Y: &y, HTML: imageHTML}}})
	if !(strings.Index(html, "Earlier") < strings.Index(html, imageHTML) && strings.Index(html, imageHTML) < strings.Index(html, "Later")) {
		t.Fatalf("positioned image order = %s", html)
	}

	body := renderTestLine("Ordinary text before the quote.", 12, 10, 400)
	quoteStart := renderTestLine("Quoted text before the figure,", 12, 60, 300)
	quoteEnd := renderTestLine("and quoted text after it.", 12, 60, 100)
	quoteStart.QuoteMember = true
	quoteEnd.QuoteMember = true
	imageY := float32(200)
	html = LinesAndImagesToHTML([][]StyledLine{{body, quoteStart, quoteEnd}}, [][]PositionedImage{{{Y: &imageY, HTML: imageHTML, QuoteMember: true}}})
	want := "<blockquote><p>Quoted text before the figure,</p>\n" + imageHTML + "\n<p>and quoted text after it.</p></blockquote>"
	if !strings.Contains(html, want) || strings.Index(html, "Ordinary text before") > strings.Index(html, "<blockquote>") {
		t.Fatalf("quote image grouping = %s", html)
	}

	html = LinesAndImagesToHTML([][]StyledLine{{renderTestLine("Page text", 12, 10, 100)}}, [][]PositionedImage{{{HTML: imageHTML}}})
	if strings.Index(html, "Page text") > strings.Index(html, imageHTML) {
		t.Fatalf("unpositioned image did not follow page text: %s", html)
	}
}

func TestLinesToHTMLMergesWrappedTitleAndDetectsHeadingDepth(t *testing.T) {
	page := []StyledLine{
		testStyledLine("A wrapped article", 22, 40, 260, true, false),
		testStyledLine("headline stays together", 22, 40, 260, true, false),
		testStyledLine("Section title", 18, 40, 240, true, false),
		testStyledLine("Subsection title", 15, 40, 220, true, false),
		testStyledLine("The article body starts here.", 12, 40, 220, false, false),
	}
	html := LinesToHTML([][]StyledLine{page})
	if !strings.HasPrefix(html, "<h2><strong>A wrapped article headline stays together</strong></h2>") {
		t.Fatalf("wrapped title was not rendered as one title: %s", html)
	}
	if !strings.Contains(html, "<h3><strong>Section title</strong></h3>") || !strings.Contains(html, "<p><b>Subsection title</b></p>") || !strings.Contains(html, "<p>The article body starts here.</p>") {
		t.Fatalf("heading hierarchy/body structure = %s", html)
	}
}

func TestLinesToHTMLKeepsLiteralDisclaimerBoldAsOwnBlock(t *testing.T) {
	page := []StyledLine{
		testStyledLine("Article body before.", 12, 20, 220, false, false),
		testStyledLine(literalMarkdownDisclaimer, 12, 20, 200, false, false),
		testStyledLine("Article body after.", 12, 20, 180, false, false),
	}
	html := LinesToHTML([][]StyledLine{page})
	want := "<p>Article body before.</p>\n<p><strong>**это не инвестиционные рекомендации**</strong></p>\n<p>Article body after.</p>"
	if html != want {
		t.Fatalf("literal disclaimer rendering = %q, want %q", html, want)
	}
}

func TestFirstRuneAndSizeHandlesInvalidUTF8(t *testing.T) {
	character, size := firstRuneAndSize("\xffx")
	if character != '\uFFFD' || size != 1 {
		t.Fatalf("firstRuneAndSize() = (%U, %d), want (U+FFFD, 1)", character, size)
	}
}

func TestGeneratedTextKeepsNormalizationAndSafeHTMLInvariants(t *testing.T) {
	random := rand.New(rand.NewSource(0x004b504150455253))
	for iteration := 0; iteration < 512; iteration++ {
		data := make([]byte, random.Intn(512))
		if _, err := random.Read(data); err != nil {
			t.Fatal(err)
		}
		raw := strings.ToValidUTF8(string(data), "\uFFFD")
		normalized := normalizeText(raw)
		if normalizeText(normalized) != normalized || strings.ContainsRune(normalized, '\x00') || strings.ContainsRune(normalized, '\uFFFD') || !utf8.ValidString(normalized) {
			t.Fatalf("normalization invariant failed for generated input %d", iteration)
		}
		html := TextToSafeHTML(normalized)
		if strings.Contains(html, "<script") || strings.Contains(html, "<img") {
			t.Fatalf("unsafe generated HTML for input %d: %s", iteration, html)
		}
		for _, fragment := range strings.Split(html, "<")[1:] {
			tag, _, found := strings.Cut(fragment, ">")
			if !found || (tag != "p" && tag != "/p") {
				t.Fatalf("unexpected generated HTML tag <%s> for input %d", tag, iteration)
			}
		}
		if classification := classifyPromotion(raw, normalized); classification != "publish" && classification != "promotional" {
			t.Fatalf("unexpected promotion classification %q", classification)
		}
	}
}

func TestXML10CharacterPredicate(t *testing.T) {
	allowed := func(character rune) bool {
		return character == '\u0009' || character == '\u000A' || character == '\u000D' ||
			(character >= '\u0020' && character <= '\uD7FF') ||
			(character >= '\uE000' && character <= '\uFFFD') ||
			(character >= '\U00010000' && character <= '\U0010FFFF')
	}
	if allowed('\u0002') || !allowed('\t') || !allowed('ё') || !allowed('\U00010000') {
		t.Fatal("XML 1.0 character range predicate mismatch")
	}
}
