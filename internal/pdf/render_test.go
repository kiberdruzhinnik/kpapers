package pdf

import (
	"strings"
	"testing"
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
	imageY := float32(200)
	html = LinesAndImagesToHTML([][]StyledLine{{body, quoteStart, quoteEnd}}, [][]PositionedImage{{{Y: &imageY, HTML: imageHTML}}})
	want := "<blockquote><p>Quoted text before the figure,</p>\n" + imageHTML + "\n<p>and quoted text after it.</p></blockquote>"
	if !strings.Contains(html, want) || strings.Index(html, "Ordinary text before") > strings.Index(html, "<blockquote>") {
		t.Fatalf("quote image grouping = %s", html)
	}

	html = LinesAndImagesToHTML([][]StyledLine{{renderTestLine("Page text", 12, 10, 100)}}, [][]PositionedImage{{{HTML: imageHTML}}})
	if strings.Index(html, "Page text") > strings.Index(html, imageHTML) {
		t.Fatalf("unpositioned image did not follow page text: %s", html)
	}
}

func TestFirstRuneAndSizeHandlesInvalidUTF8(t *testing.T) {
	character, size := firstRuneAndSize("\xffx")
	if character != '\uFFFD' || size != 1 {
		t.Fatalf("firstRuneAndSize() = (%U, %d), want (U+FFFD, 1)", character, size)
	}
}
