//go:build pdf_oxide_native && cgo

package pdf

import (
	"strings"
	"testing"

	sourcepdf "github.com/giraffesyo/pdf"
)

func TestNeedsSourceSpacingRecoveryDetectsLongPunctuationWords(t *testing.T) {
	for _, test := range []struct {
		name string
		word string
		want bool
	}{
		{name: "slash", word: "alpha/beta", want: true},
		{name: "quote", word: `fixed"yield`, want: true},
		{name: "short punctuation", word: "a/b", want: false},
		{name: "plain long word", word: "plainword", want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			lines := []TextLine{TextLineFromWords([]Word{{Text: test.word}})}
			if got := needsSourceSpacingRecovery(lines); got != test.want {
				t.Fatalf("needsSourceSpacingRecovery(%q) = %t, want %t", test.word, got, test.want)
			}
		})
	}
}

func TestSourceSpacingRecoverySplitsMergedNativeWord(t *testing.T) {
	word := WordFromChars([]TextChar{
		{Char: 'a', BBox: NewRect(10, 20, 5, 12), FontSize: 12, Sequence: 1},
		{Char: 'b', BBox: NewRect(15, 20, 5, 12), FontSize: 12, Sequence: 2},
		{Char: 'c', BBox: NewRect(20, 20, 5, 12), FontSize: 12, Sequence: 3},
		{Char: 'd', BBox: NewRect(25, 20, 5, 12), FontSize: 12, Sequence: 4},
		{Char: '/', BBox: NewRect(30, 20, 3, 12), FontSize: 12, Sequence: 5},
		{Char: 'e', BBox: NewRect(33, 20, 5, 12), FontSize: 12, Sequence: 6},
		{Char: 'f', BBox: NewRect(38, 20, 5, 12), FontSize: 12, Sequence: 7},
		{Char: 'g', BBox: NewRect(43, 20, 5, 12), FontSize: 12, Sequence: 8},
	})
	lines := []TextLine{TextLineFromWords([]Word{word})}
	if got := repairSourceWordSpacing(lines, "abcd/ efg"); got != 1 {
		t.Fatalf("repaired word count = %d, want 1", got)
	}
	if got, want := lines[0].Text, "abcd/ efg"; got != want {
		t.Fatalf("source-repaired line = %q, want %q", got, want)
	}
	if len(lines[0].Words) != 2 || lines[0].Words[0].Text != "abcd/" || lines[0].Words[1].Text != "efg" {
		t.Fatalf("source-repaired words = %#v", lines[0].Words)
	}
}

func TestSourceSpacingRecoverySkipsAmbiguousOrUnrelatedLines(t *testing.T) {
	word := Word{Text: "abcd/efg", BBox: NewRect(10, 20, 38, 12), AvgFontSize: 12}
	for _, sourceText := range []string{"abcd/efg", "abcd/ efg\nabcd/ efg", "unrelated / text"} {
		lines := []TextLine{TextLineFromWords([]Word{word})}
		if got := repairSourceWordSpacing(lines, sourceText); got != 0 {
			t.Errorf("source %q repaired %d words, want 0", sourceText, got)
		}
		if got, want := lines[0].Text, word.Text; got != want {
			t.Errorf("source %q changed line to %q, want %q", sourceText, got, want)
		}
	}

	line := []TextLine{TextLineFromWords([]Word{{Text: "abcd/efg"}})}
	if got := repairSourceWordSpacing(line, "abcd/ efg"); got != 0 {
		t.Fatalf("line without native character boxes repaired %d words, want 0", got)
	}
	if got, want := line[0].Text, "abcd/efg"; got != want {
		t.Fatalf("line without native character boxes changed to %q, want %q", got, want)
	}
}

func TestCompatibleRecoveredWordKeepsNativeMappedCharacters(t *testing.T) {
	for _, test := range []struct {
		name                string
		original, recovered string
		replacement         bool
		want                bool
	}{
		{name: "replacement glyph with omitted digits", original: "141", recovered: "161418750", replacement: true, want: true},
		{name: "replacement word preserves readable characters", original: "na\uFFFDce", recovered: "nance", replacement: true, want: true},
		{name: "unrelated text is rejected", original: "141", recovered: "987654321", replacement: true, want: false},
		{name: "partial mapping preserves context", original: "nance.yahoo.com", recovered: "finance.yahoo.com", want: true},
		{name: "short adjacent prefix is rejected", original: "но", recovered: "лно", want: false},
		{name: "short adjacent suffix is rejected", original: "или", recovered: "илис", want: false},
		{name: "duplicate edge punctuation is rejected", original: "Минфином)", recovered: "Минфином))", want: false},
		{name: "unrelated word without replacement is rejected", original: "proposal", recovered: "unrelated", want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := compatibleRecoveredWord(test.original, test.recovered, test.replacement); got != test.want {
				t.Fatalf("compatibleRecoveredWord(%q, %q, %t) = %t, want %t", test.original, test.recovered, test.replacement, got, test.want)
			}
		})
	}
}

func TestRecoveryKeepsNumericValuesAndURLsContiguous(t *testing.T) {
	for _, test := range []struct {
		name, original, recovered string
	}{
		{name: "percentage", original: "38,\uFFFD%", recovered: "38,8%"},
		{name: "signed percentage", original: "+6,\uFFFD%", recovered: "+6,8%"},
		{name: "URL numeric identifier", original: "https://example.com/news/0055-1\uFFFD750.html", recovered: "https://example.com/news/0055-161418750.html"},
	} {
		t.Run(test.name, func(t *testing.T) {
			sourceGlyphs := []sourcepdf.Glyph{{Text: test.recovered}}
			if !compatibleRecoveredWord(test.original, test.recovered, true) {
				t.Fatalf("source recovery rejected %q -> %q", test.original, test.recovered)
			}
			if !sourcePageContainsWord("", sourceGlyphs, test.recovered) {
				t.Fatalf("source glyph evidence did not contain %q", test.recovered)
			}
			line := TextLineFromWords([]Word{{Text: test.original}})
			replaceWords(&line, wordRange{start: 0, end: 1}, test.recovered)
			if line.Text != test.recovered || strings.ContainsAny(line.Text, " \t\r\n") {
				t.Fatalf("recovered token = %q, want contiguous %q", line.Text, test.recovered)
			}
		})
	}

	t.Run("candidate without matching source evidence remains unchanged", func(t *testing.T) {
		original := "38,\uFFFD%"
		candidate := "38,9%"
		line := TextLineFromWords([]Word{{Text: original}})
		sourceGlyphs := []sourcepdf.Glyph{{Text: "38,8%"}}
		if !compatibleRecoveredWord(original, candidate, true) {
			t.Fatalf("candidate must pass shape validation to exercise source-evidence rejection")
		}
		if sourcePageContainsWord("", sourceGlyphs, candidate) {
			t.Fatalf("source glyph evidence unexpectedly matched ambiguous candidate %q", candidate)
		}
		if compatibleRecoveredWord(original, candidate, true) && sourcePageContainsWord("", sourceGlyphs, candidate) {
			replaceWords(&line, wordRange{start: 0, end: 1}, candidate)
		}
		if line.Text != original {
			t.Fatalf("ambiguous candidate changed token to %q", line.Text)
		}
	})
}

func TestSourcePageContainsWordUsesPositionedGlyphEvidence(t *testing.T) {
	glyphs := []sourcepdf.Glyph{{Text: "finance.yahoo.com/news/"}, {Text: "france-approves-proposal.html"}}
	if !sourcePageContainsWord("nance.yahoo.com/news/france-approves-proposal.html", glyphs, "finance.yahoo.com/news/france-approves-proposal.html") {
		t.Fatal("positioned source glyph sequence was not accepted when assembled page text omitted a character")
	}
	if sourcePageContainsWord("unrelated text", glyphs, "finance.yahoo.com/missing") {
		t.Fatal("unrelated source glyph sequence was accepted")
	}
}
