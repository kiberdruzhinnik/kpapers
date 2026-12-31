package pdf

import (
	"fmt"
	"strings"
	"sync"
	"unicode"

	gohunspell "github.com/documatrix/go-hunspell"
	"github.com/kiberdruzhinnik/kpapers/data/russian-hunspell"
)

var getRussianDictionary = sync.OnceValues(loadRussianDictionary)

func loadRussianDictionary() (*gohunspell.Dictionary, error) {
	affixes, err := russianhunspell.FS.ReadFile("ru_RU.aff")
	if err != nil {
		return nil, fmt.Errorf("read embedded Russian Hunspell affix file: %w", err)
	}
	words, err := russianhunspell.FS.ReadFile("ru_RU.dic")
	if err != nil {
		return nil, fmt.Errorf("read embedded Russian Hunspell dictionary: %w", err)
	}
	dictionary, err := gohunspell.OpenBytes(affixes, words)
	if err != nil {
		return nil, fmt.Errorf("parse embedded Russian Hunspell dictionary: %w", err)
	}
	return dictionary, nil
}

// InitializeHunspell loads and validates the embedded dictionary. API startup
// calls this before accepting requests so extraction never runs with a silent
// dictionary fallback.
func InitializeHunspell() error {
	_, err := getRussianDictionary()
	return err
}

func mustRussianDictionary() *gohunspell.Dictionary {
	dictionary, err := getRussianDictionary()
	if err != nil {
		panic(fmt.Errorf("Russian Hunspell dictionary was not initialized: %w", err))
	}
	return dictionary
}

func lexicalLineHyphen(previous, next string) bool {
	left, right, ok := lineHyphenFragments(previous, next)
	if !ok || !isRussianWord(left) || !isRussianWord(right) {
		return false
	}
	dictionary := mustRussianDictionary()
	joinedIsWord := dictionary.Spell(strings.ToLower(left + right))
	hyphenatedIsWord := dictionary.Spell(strings.ToLower(left + "-" + right))
	return preserveRussianHyphen(joinedIsWord, hyphenatedIsWord)
}

func preserveRussianHyphen(joinedIsWord, hyphenatedIsWord bool) bool {
	return !joinedIsWord || hyphenatedIsWord
}

func discretionaryLineHyphen(previous, next string) bool {
	left, right, ok := lineHyphenFragments(previous, next)
	if !ok || !isRussianWord(left) || !isRussianWord(right) {
		return false
	}
	dictionary := mustRussianDictionary()
	joinedIsWord := dictionary.Spell(strings.ToLower(left + right))
	hyphenatedIsWord := dictionary.Spell(strings.ToLower(left + "-" + right))
	return joinedIsWord && !hyphenatedIsWord
}

func lineHyphenFragments(previous, next string) (string, string, bool) {
	previous = strings.TrimRightFunc(previous, unicode.IsSpace)
	next = strings.TrimLeftFunc(next, unicode.IsSpace)
	previousRunes := []rune(previous)
	if len(previousRunes) == 0 || !isLineHyphen(previousRunes[len(previousRunes)-1]) {
		return "", "", false
	}
	previousRunes = previousRunes[:len(previousRunes)-1]

	leftStart := len(previousRunes)
	for leftStart > 0 && unicode.IsLetter(previousRunes[leftStart-1]) {
		leftStart--
	}
	if leftStart == len(previousRunes) {
		return "", "", false
	}

	nextRunes := []rune(next)
	rightEnd := 0
	for rightEnd < len(nextRunes) && unicode.IsLetter(nextRunes[rightEnd]) {
		rightEnd++
	}
	if rightEnd == 0 {
		return "", "", false
	}
	return string(previousRunes[leftStart:]), string(nextRunes[:rightEnd]), true
}

func isLineHyphen(character rune) bool {
	return character == '-' || character == '‐' || character == '‑'
}

func isRussianWord(word string) bool {
	if word == "" {
		return false
	}
	for _, character := range word {
		if !((character >= 'а' && character <= 'я') || (character >= 'А' && character <= 'Я') || character == 'ё' || character == 'Ё') {
			return false
		}
	}
	return true
}

func isWordHyphenPredecessor(character rune) bool {
	return unicode.IsLetter(character) || unicode.IsDigit(character)
}

func hyphenatedLineContinuation(previous, next string) bool {
	previous = strings.TrimRightFunc(previous, unicode.IsSpace)
	next = strings.TrimLeftFunc(next, unicode.IsSpace)
	previousRunes := []rune(previous)
	if len(previousRunes) < 2 || !isLineHyphen(previousRunes[len(previousRunes)-1]) {
		return false
	}
	if !isWordHyphenPredecessor(previousRunes[len(previousRunes)-2]) {
		return false
	}
	nextRunes := []rune(next)
	return (len(nextRunes) > 0 && unicode.IsLower(nextRunes[0])) || lexicalLineHyphen(previous, next)
}

func pushLineSeparator(target *[]StyledRun, nextRuns []StyledRun) {
	if target == nil || len(*target) == 0 {
		return
	}
	runs := *target
	previous := &runs[len(runs)-1]
	var next *StyledRun
	if len(nextRuns) > 0 {
		next = &nextRuns[0]
	}
	previousHasSpace := lastRuneIsSpace(previous.Text)
	nextHasSpace := next != nil && firstRuneIsSpace(next.Text)
	previousBold, previousItalic := previous.Bold, previous.Italic
	nextBold, nextItalic := false, false
	if next != nil {
		nextBold, nextItalic = next.Bold, next.Italic
	}
	var previousText, nextText strings.Builder
	for _, run := range runs {
		previousText.WriteString(run.Text)
	}
	for _, run := range nextRuns {
		nextText.WriteString(run.Text)
	}
	if hyphenatedLineContinuation(previousText.String(), nextText.String()) {
		if discretionaryLineHyphen(previousText.String(), nextText.String()) {
			removeLineEndingHyphenFromRuns(&runs)
		}
		*target = runs
		return
	}
	if previousHasSpace || nextHasSpace {
		return
	}
	pushStyledChar(target, ' ', previousBold && nextBold, previousItalic && nextItalic)
}

func pushStyledChar(runs *[]StyledRun, character rune, bold, italic bool) {
	if runs == nil {
		return
	}
	current := *runs
	if len(current) > 0 && current[len(current)-1].Bold == bold && current[len(current)-1].Italic == italic {
		current[len(current)-1].Text += string(character)
		return
	}
	*runs = append(current, StyledRun{Text: string(character), Bold: bold, Italic: italic})
}

func removeLineEndingHyphenFromRuns(runs *[]StyledRun) {
	if runs == nil || len(*runs) == 0 {
		return
	}
	current := *runs
	last := &current[len(current)-1]
	last.Text = strings.TrimRightFunc(last.Text, unicode.IsSpace)
	if last.Text != "" {
		lastRunes := []rune(last.Text)
		if isLineHyphen(lastRunes[len(lastRunes)-1]) {
			last.Text = string(lastRunes[:len(lastRunes)-1])
		}
	}
	for len(current) > 0 && current[len(current)-1].Text == "" {
		current = current[:len(current)-1]
	}
	*runs = current
}

func lastRuneIsSpace(text string) bool {
	last := rune(0)
	for _, character := range text {
		last = character
	}
	return unicode.IsSpace(last)
}

func firstRuneIsSpace(text string) bool {
	first, _ := firstRune(text)
	return unicode.IsSpace(first)
}

func firstRune(text string) (rune, bool) {
	for _, character := range text {
		return character, true
	}
	return 0, false
}
