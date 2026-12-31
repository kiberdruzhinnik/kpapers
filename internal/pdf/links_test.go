package pdf

import (
	"strings"
	"testing"
)

func TestRepairWrappedURLKeepsCharactersAndLineTextInSync(t *testing.T) {
	uri := "https://example.com/long-path-part-end"
	lines := []TextLine{
		TextLineFromWords([]Word{
			linkTestWord("See", 0, 20),
			linkTestWord("example.com/", 10, 20),
			linkTestWord("long-path-", 22, 20),
		}),
		TextLineFromWords([]Word{
			linkTestWord("part", 0, 0),
			linkTestWord("end)", 4, 0),
			linkTestWord("after", 12, 0),
		}),
	}
	targets := map[string][][4]float64{
		uri: {{9, 19, 32, 21}, {0, 0, 7, 1}},
	}
	repairWrappedURLs(lines, targets)

	if len(lines[0].Words) != 2 || lines[0].Words[1].Text != "example.com/long-path-part-end)" {
		var texts []string
		for _, word := range lines[0].Words {
			texts = append(texts, word.Text)
		}
		t.Fatalf("repaired upper line words = %q", texts)
	}
	if lines[0].Text != "See example.com/long-path-part-end)" || lines[1].Text != "after" {
		t.Fatalf("repaired line text = %q / %q", lines[0].Text, lines[1].Text)
	}
	for _, word := range allWords(lines) {
		if got := charsText(word.Chars); got != word.Text {
			t.Errorf("word characters = %q, want %q", got, word.Text)
		}
	}
}

func TestRepairWrappedURLSplitsMergedWordAtLinkBoundary(t *testing.T) {
	uri := "https://example.com/long-path-part-end"
	lines := []TextLine{
		TextLineFromWords([]Word{linkTestWord("Seeexample.com/long-path-", 0, 20)}),
		TextLineFromWords([]Word{
			linkTestWord("part", 0, 0),
			linkTestWord("end", 4, 0),
			linkTestWord(")", 7, 0),
			linkTestWord("after", 12, 0),
		}),
	}
	targets := map[string][][4]float64{
		uri: {{3, 19, 27, 21}, {0, 0, 7, 1}},
	}
	repairWrappedURLs(lines, targets)

	if got, want := lines[0].Text, "See example.com/long-path-part-end)"; got != want {
		t.Fatalf("merged URL repair = %q, want %q", got, want)
	}
	if lines[1].Text != "after" {
		t.Fatalf("lower wrapped line = %q, want %q", lines[1].Text, "after")
	}
	if len(lines[0].Words) != 2 || len(lines[0].Words[1].Chars) == 0 || !lines[0].Words[1].Chars[0].Synthetic {
		t.Fatalf("split URL word was not replaced with synthetic characters: %#v", lines[0].Words)
	}
	for _, word := range allWords(lines) {
		if got := charsText(word.Chars); got != word.Text {
			t.Errorf("word characters = %q, want %q", got, word.Text)
		}
	}
}

func TestRepairPageTextProtectsLinkedDecimalsAndRepairsUnlinkedDecimals(t *testing.T) {
	linked := []TextLine{TextLineFromWords([]Word{
		decimalTestWord("12", 0, 10, 10),
		decimalTestWord("34", 16, 10, 10),
	})}
	repairPageText(linked, []LinkAnnotation{{URI: "https://example.com/", Rect: NewRect(15, -1, 12, 12)}})
	if linked[0].Text != "12 34" {
		t.Fatalf("linked decimal = %q", linked[0].Text)
	}

	unlinked := []TextLine{TextLineFromWords([]Word{
		decimalTestWord("12", 0, 10, 10),
		decimalTestWord("34", 16, 10, 10),
	})}
	repairPageText(unlinked, []LinkAnnotation{{URI: "https://example.com/with space", Rect: NewRect(15, 9, 12, 12)}})
	if unlinked[0].Text != "12.34" {
		t.Fatalf("invalid link URI still protected decimal: %q", unlinked[0].Text)
	}
}

func TestRepairPageTextDoesNotJoinURLDigitsAsDecimal(t *testing.T) {
	line := TextLineFromWords([]Word{
		{Text: "https://example.com/news/", BBox: NewRect(-220, 10, 220, 10), AvgFontSize: 10},
		decimalTestWord("223", 0, 10, 10),
		decimalTestWord("2", 16, 10, 10),
	})
	lines := []TextLine{line}
	repairPageText(lines, nil)
	if got, want := lines[0].Text, "https://example.com/news/ 223 2"; got != want {
		t.Fatalf("URL numeric tail = %q, want %q", got, want)
	}
}

func TestRepairPageTextRestoresCorruptedAnnotatedURL(t *testing.T) {
	uri := "https://finance.yahoo.com/news/france-approves-proposal-0055-161418750.html"
	first := linkTestWord("nance.yahoo.com/news/france-approves-proposal-0055-1", 0, 10)
	second := linkTestWord("141", first.BBox.Right()+1, 10)
	third := linkTestWord("750.html", second.BBox.Right()+1, 10)
	line := TextLineFromWords([]Word{first, second, third})
	lines := []TextLine{line}
	annotation := LinkAnnotation{URI: uri, Rect: NewRect(-1, 9, third.BBox.Right()+2, 12)}
	repairPageText(lines, []LinkAnnotation{annotation})
	if got, want := lines[0].Text, "finance.yahoo.com/news/france-approves-proposal-0055-161418750.html"; got != want {
		t.Fatalf("annotated URL = %q, want %q", got, want)
	}
}

func TestRepairPageTextRestoresCorruptedAnnotatedURLAcrossLines(t *testing.T) {
	uri := "https://finance.yahoo.com/news/france-approves-proposal-0055-161418750.html"
	first := linkTestWord("nance.yahoo.com/news/france-approves-proposal-0055-1", 10, 10)
	second := linkTestWord("141", 0, 0)
	third := linkTestWord("750.html", 4, 0)
	lines := []TextLine{
		TextLineFromWords([]Word{linkTestWord("before", 0, 10), first}),
		TextLineFromWords([]Word{second, third, linkTestWord(")", 13, 0), linkTestWord("after", 16, 0)}),
	}
	annotations := []LinkAnnotation{
		{URI: uri, Rect: NewRect(9, 9, 100, 12)},
		{URI: uri, Rect: NewRect(-1, -1, 13, 10)},
	}
	rects := [][4]float64{{9, 9, 109, 21}, {-1, -1, 12, 9}}
	upper, upperOK := linkedWordRange(lines[0].Words, rects)
	lower, lowerOK := linkedWordRange(lines[1].Words, rects)
	visible := ""
	if upperOK && lowerOK {
		visible = joinedWords(lines[0], upper) + joinedWords(lines[1], lower)
	}
	t.Logf("annotation ranges upper=%+v/%t lower=%+v/%t visible=%q matches=%t", upper, upperOK, lower, lowerOK, visible, matchesAnnotatedURL(visible, strings.TrimPrefix(uri, "https://")))

	repairPageText(lines, annotations)

	if got, want := lines[0].Text, "before finance.yahoo.com/news/france-approves-proposal-0055-161418750.html"; got != want {
		t.Fatalf("multi-line annotated URL = %q, want %q", got, want)
	}
	if got, want := lines[1].Text, ") after"; got != want {
		t.Fatalf("lower URL line = %q, want %q", got, want)
	}
	for _, word := range allWords(lines) {
		if got := charsText(word.Chars); got != word.Text {
			t.Errorf("word characters = %q, want %q", got, word.Text)
		}
	}
}

func TestRepairWrappedURLFromMarkdownTarget(t *testing.T) {
	uri := "https://finance.yahoo.com/news/france-approves-proposal-0055-161418750.html"
	lines := []TextLine{
		TextLineFromWords([]Word{
			linkTestWord("before", 0, 10),
			linkTestWord("nance.yahoo.com/news/france-approves-", 10, 10),
		}),
		TextLineFromWords([]Word{
			linkTestWord("proposal-0055-1", 0, 0),
			linkTestWord("141", 18, 0),
			linkTestWord("750.html),", 22, 0),
			linkTestWord("after", 35, 0),
		}),
	}
	lowerBBox := lines[1].BBox

	repairWrappedURLsFromMarkdownTargets(lines, "[broken link]("+uri+")")

	if got, want := lines[0].Text, "before finance.yahoo.com/news/france-approves-proposal-0055-161418750.html),"; got != want {
		t.Fatalf("upper repaired line = %q, want %q", got, want)
	}
	if got, want := lines[1].Text, "after"; got != want {
		t.Fatalf("lower repaired line = %q, want %q", got, want)
	}
	if lines[1].BBox != lowerBBox {
		t.Fatalf("lower line box changed from %+v to %+v", lowerBBox, lines[1].BBox)
	}
	for _, word := range allWords(lines) {
		if got := charsText(word.Chars); got != word.Text {
			t.Errorf("word characters = %q, want %q", got, word.Text)
		}
	}
}

func TestRepairWrappedURLFromSourceGlyphTextWithoutAnnotation(t *testing.T) {
	lines := []TextLine{
		TextLineFromWords([]Word{
			linkTestWord("before", 0, 10),
			linkTestWord("nance.yahoo.com/news/france-approves-", 10, 10),
		}),
		TextLineFromWords([]Word{
			linkTestWord("proposal-0055-1", 0, 0),
			linkTestWord("141", 18, 0),
			linkTestWord("750.html),", 22, 0),
			linkTestWord("after", 35, 0),
		}),
	}
	lowerBBox := lines[1].BBox

	repaired := repairWrappedURLsFromSourceText(lines, "Text (finance.yahoo.com/news/france-approves-\nproposal-0055-161418750.html), after")

	if repaired != 1 {
		t.Fatalf("source URL repair count = %d, want 1", repaired)
	}
	if got, want := lines[0].Text, "before finance.yahoo.com/news/france-approves-proposal-0055-161418750.html),"; got != want {
		t.Fatalf("upper repaired line = %q, want %q", got, want)
	}
	if got, want := lines[1].Text, "after"; got != want {
		t.Fatalf("lower repaired line = %q, want %q", got, want)
	}
	if lines[1].BBox != lowerBBox {
		t.Fatalf("lower line box changed from %+v to %+v", lowerBBox, lines[1].BBox)
	}
	for _, word := range allWords(lines) {
		if got := charsText(word.Chars); got != word.Text {
			t.Errorf("word characters = %q, want %q", got, word.Text)
		}
	}
	if targets := sourceTextURLTargets("https://example.com/a?b=c.\n"); len(targets) != 1 || targets[0] != "https://example.com/a?b=c" {
		t.Fatalf("source URL targets = %q", targets)
	}
}

func TestMarkdownLinkTargetsExtractsOnlyWebDestinations(t *testing.T) {
	markdown := "[plain](https://example.com/a) [mail](mailto:hello@example.com) [paren](<https://example.com/b>)"
	got := markdownLinkTargets(markdown)
	want := []string{"https://example.com/a", "https://example.com/b"}
	if len(got) != len(want) {
		t.Fatalf("Markdown link targets = %q, want %q", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("Markdown link targets = %q, want %q", got, want)
		}
	}
}

func TestLinkURIValidationMatchesAnnotationFilter(t *testing.T) {
	for _, test := range []struct {
		uri  string
		want bool
	}{
		{"https://example.com/a", true},
		{"", false},
		{"https://example.com/a b", false},
		{"https://example.com/\n", false},
		{"https://example.com/" + strings.Repeat("x", 2040), false},
	} {
		if got := validLinkURI(test.uri); got != test.want {
			t.Errorf("validLinkURI(%q) = %t, want %t", test.uri, got, test.want)
		}
	}
}

func TestCorrectedURLRejectsNonWrappedOrMismatchedLinks(t *testing.T) {
	for _, test := range []struct {
		uri, left, right string
	}{
		{"mailto:user@example.com", "example.com/long-path-", "part"},
		{"https://example.com/long-path-part-end", "example.com/short-", "part"},
		{"https://example.com/long-path-part-end", "example.com/long-path-", "unrelated"},
	} {
		if got, ok := correctedURL(test.uri, test.left, test.right); ok {
			t.Errorf("correctedURL unexpectedly accepted %q: %q", test.uri, got)
		}
	}
}

func allWords(lines []TextLine) []Word {
	var words []Word
	for _, line := range lines {
		words = append(words, line.Words...)
	}
	return words
}

func linkTestWord(text string, x, y float32) Word {
	chars := make([]TextChar, 0, len([]rune(text)))
	index := 0
	for _, character := range text {
		chars = append(chars, TextChar{
			Char:     character,
			BBox:     NewRect(x+float32(index), y, 1, 10),
			FontName: "Fixture",
			FontSize: 10,
		})
		index++
	}
	return WordFromChars(chars)
}
