package pdf

import (
	"strings"
	"testing"
)

func TestInitializeHunspellLoadsEmbeddedRussianDictionary(t *testing.T) {
	if err := InitializeHunspell(); err != nil {
		t.Fatalf("initialize embedded Russian Hunspell dictionary: %v", err)
	}
}

func TestRussianHunspellGoldenSplitVectors(t *testing.T) {
	if err := InitializeHunspell(); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		joined, hyphenated string
		joinedWord         bool
		hyphenWord         *bool
	}{
		{"пристрастились", "пристрасти-лись", true, boolPointer(false)},
		{"достопримечательностями", "достопримечатель-ностями", true, boolPointer(false)},
		{"вовторых", "во-вторых", false, nil},
		{"неизвестнословонеизвестнаячасть", "неизвестнослово-неизвестнаячасть", false, nil},
		{"frozenthawed", "frozen-thawed", false, nil},
	}
	dictionary := mustRussianDictionary()
	for _, test := range cases {
		t.Run(test.joined, func(t *testing.T) {
			if got := dictionary.Spell(test.joined); got != test.joinedWord {
				t.Errorf("Spell(%q) = %t, want %t", test.joined, got, test.joinedWord)
			}
			if test.hyphenWord != nil {
				if got := dictionary.Spell(test.hyphenated); got != *test.hyphenWord {
					t.Errorf("Spell(%q) = %t, want %t", test.hyphenated, got, *test.hyphenWord)
				}
			}
		})
	}
}

func boolPointer(value bool) *bool { return &value }

func TestRussianLineHyphenDecisionsMatchGoldenVectors(t *testing.T) {
	cases := []struct {
		previous, next         string
		lexical, discretionary bool
	}{
		{"пристрасти-", "лись", false, true},
		{"достопримечатель-", "ностями", false, true},
		{"во-", "вторых", true, false},
		{"неизвестнослово-", "неизвестнаячасть", true, false},
		{"frozen-", "thawed", false, false},
		{"Rаpporteur-", "other", false, false},
		{"18-", "летняя", false, false},
		{"PDF-", "файл", false, false},
		{"18‐", "летняя", false, false},
		{"18‑", "летняя", false, false},
	}
	for _, test := range cases {
		t.Run(test.previous+test.next, func(t *testing.T) {
			if got := lexicalLineHyphen(test.previous, test.next); got != test.lexical {
				t.Errorf("lexicalLineHyphen() = %t, want %t", got, test.lexical)
			}
			if got := discretionaryLineHyphen(test.previous, test.next); got != test.discretionary {
				t.Errorf("discretionaryLineHyphen() = %t, want %t", got, test.discretionary)
			}
		})
	}
}

func TestPreserveRussianHyphenTruthTable(t *testing.T) {
	for _, test := range []struct{ joined, hyphenated, want bool }{
		{true, false, false},
		{false, true, true},
		{true, true, true},
		{false, false, true},
	} {
		if got := preserveRussianHyphen(test.joined, test.hyphenated); got != test.want {
			t.Errorf("preserveRussianHyphen(%t, %t) = %t, want %t", test.joined, test.hyphenated, got, test.want)
		}
	}
}

func TestPushLineSeparatorRejoinsDiscretionaryHyphens(t *testing.T) {
	runs := []StyledRun{{Text: "пристрасти-"}}
	next := []StyledRun{{Text: "лись"}}
	pushLineSeparator(&runs, next)
	appendRuns(&runs, next)
	if got := runsText(runs); got != "пристрастились" {
		t.Fatalf("rejoined line = %q", got)
	}

	runs = []StyledRun{{Text: "18-"}}
	next = []StyledRun{{Text: "летняя"}}
	pushLineSeparator(&runs, next)
	appendRuns(&runs, next)
	if got := runsText(runs); got != "18-летняя" {
		t.Fatalf("preserved line hyphen = %q", got)
	}
}

func runsText(runs []StyledRun) string {
	var text string
	for _, run := range runs {
		text += run.Text
	}
	return text
}

func TestHyphenatedLineContinuationRequiresAlphanumericStem(t *testing.T) {
	if err := InitializeHunspell(); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		previous, next string
		want           bool
	}{
		{"пристрасти-", "лись", true},
		{"18-", "летняя", true},
		{"30-", "летней", true},
		{"во-", "вторых", true},
		{"Украина-", "Россия", true},
		{"материален? -", "но,", false},
		{"вопрос?-", "но,", false},
		{"«цитата» -", "продолжение", false},
		{"-", "лись", false},
	} {
		if got := hyphenatedLineContinuation(test.previous, test.next); got != test.want {
			t.Errorf("hyphenatedLineContinuation(%q, %q) = %t, want %t", test.previous, test.next, got, test.want)
		}
	}
}

func TestPushLineSeparatorDoesNotGlueStandaloneDashToNextLine(t *testing.T) {
	runs := []StyledRun{{Text: "— Мир может быть вполне материален? -", Italic: true}}
	next := []StyledRun{{Text: "но, если будем последовательны", Italic: false}}
	pushLineSeparator(&runs, next)
	appendRuns(&runs, next)
	got := runsText(runs)
	if strings.Contains(got, "?-но") || strings.Contains(got, "?но") {
		t.Fatalf("standalone dash glued to next line: %q", got)
	}
	if !strings.Contains(got, "материален? - но,") {
		t.Fatalf("separator space missing around standalone dash: %q", got)
	}
}
