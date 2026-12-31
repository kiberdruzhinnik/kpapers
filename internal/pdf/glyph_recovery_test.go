//go:build pdf_oxide_native && cgo

package pdf

import "testing"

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
		{Char: '/', BBox: NewRect(25, 20, 3, 12), FontSize: 12, Sequence: 4},
		{Char: 'd', BBox: NewRect(28, 20, 5, 12), FontSize: 12, Sequence: 5},
		{Char: 'e', BBox: NewRect(33, 20, 5, 12), FontSize: 12, Sequence: 6},
		{Char: 'f', BBox: NewRect(38, 20, 5, 12), FontSize: 12, Sequence: 7},
	})
	lines := []TextLine{TextLineFromWords([]Word{word})}
	if got := repairSourceWordSpacing(lines, "abc/ def"); got != 1 {
		t.Fatalf("repaired word count = %d, want 1", got)
	}
	if got, want := lines[0].Text, "abc/ def"; got != want {
		t.Fatalf("source-repaired line = %q, want %q", got, want)
	}
	if len(lines[0].Words) != 2 || lines[0].Words[0].Text != "abc/" || lines[0].Words[1].Text != "def" {
		t.Fatalf("source-repaired words = %#v", lines[0].Words)
	}
}

func TestSourceSpacingRecoverySkipsAmbiguousOrUnrelatedLines(t *testing.T) {
	word := Word{Text: "abc/def", BBox: NewRect(10, 20, 33, 12), AvgFontSize: 12}
	for _, sourceText := range []string{"abc/def", "abc/ def\nabc/ def", "unrelated / text"} {
		lines := []TextLine{TextLineFromWords([]Word{word})}
		if got := repairSourceWordSpacing(lines, sourceText); got != 0 {
			t.Errorf("source %q repaired %d words, want 0", sourceText, got)
		}
		if got, want := lines[0].Text, word.Text; got != want {
			t.Errorf("source %q changed line to %q, want %q", sourceText, got, want)
		}
	}

	line := []TextLine{TextLineFromWords([]Word{{Text: "alpha/beta"}})}
	if got := repairSourceWordSpacing(line, "alpha/ beta"); got != 0 {
		t.Fatalf("line without native character boxes repaired %d words, want 0", got)
	}
	if got, want := line[0].Text, "alpha/beta"; got != want {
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
		{name: "unrelated word without replacement is rejected", original: "proposal", recovered: "unrelated", want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := compatibleRecoveredWord(test.original, test.recovered, test.replacement); got != test.want {
				t.Fatalf("compatibleRecoveredWord(%q, %q, %t) = %t, want %t", test.original, test.recovered, test.replacement, got, test.want)
			}
		})
	}
}
