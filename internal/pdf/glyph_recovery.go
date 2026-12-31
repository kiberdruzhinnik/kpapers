//go:build pdf_oxide_native && cgo

package pdf

import (
	"bytes"
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	sourcepdf "github.com/giraffesyo/pdf"
)

type nativeTextRecovery struct {
	once      sync.Once
	document  *sourcepdf.Document
	err       error
	recovered atomic.Int64
}

func needsSourceSpacingRecovery(lines []TextLine) bool {
	for _, line := range lines {
		for _, word := range line.Words {
			if len([]rune(word.Text)) >= 8 &&
				(strings.Contains(word.Text, "/") || strings.ContainsAny(word.Text, "\"'")) {
				return true
			}
		}
	}
	return false
}

func (recovery *nativeTextRecovery) sourcePage(content []byte, pageIndex int) (sourcepdf.Page, error) {
	recovery.once.Do(func() {
		recovery.document, recovery.err = sourcepdf.Extract(context.Background(), bytes.NewReader(content), int64(len(content)))
	})
	if recovery.err != nil {
		return sourcepdf.Page{}, recovery.err
	}
	if pageIndex < 0 || pageIndex >= len(recovery.document.Pages) {
		return sourcepdf.Page{}, errors.New("source glyph decoder page index is out of range")
	}
	return recovery.document.Pages[pageIndex], nil
}

func (recovery *nativeTextRecovery) repairPage(lines []TextLine, content []byte, pageIndex int) int {
	page, err := recovery.sourcePage(content, pageIndex)
	if err != nil {
		return 0
	}
	sourceText := page.Text()
	pageText := normalizeRecoveryWhitespace(sourceText)
	repaired := 0
	for lineIndex := range lines {
		for wordIndex := 0; wordIndex < len(lines[lineIndex].Words); wordIndex++ {
			word := lines[lineIndex].Words[wordIndex]
			candidate, ok := recoveredWordFromSourceGlyphs(page, lines[lineIndex], word)
			if !ok || candidate == word.Text || !sourcePageContainsWord(pageText, page.Glyphs, candidate) {
				continue
			}
			replaceWords(&lines[lineIndex], wordRange{start: wordIndex, end: wordIndex + 1}, candidate)
			repaired++
		}
	}
	repaired += repairWrappedURLsFromSourceText(lines, sourceText)
	repaired += repairSourceWordSpacing(lines, sourceText)
	recovery.recovered.Add(int64(repaired))
	return repaired
}

// sourcePageContainsWord accepts either the decoder's assembled page text or
// its positioned glyph stream as source evidence. Some PDFs have broken font
// mappings that make Page.Text omit characters even though the same decoder
// exposes their glyph text and geometry; requiring Page.Text alone would
// prevent recovery of those characters.
func sourcePageContainsWord(pageText string, glyphs []sourcepdf.Glyph, candidate string) bool {
	if strings.Contains(normalizeRecoveryWhitespace(pageText), candidate) {
		return true
	}
	var glyphText strings.Builder
	for _, glyph := range glyphs {
		glyphText.WriteString(glyph.Text)
	}
	return strings.Contains(string(compactRunes([]rune(glyphText.String()))), string(compactRunes([]rune(candidate))))
}

// repairSourceWordSpacing uses a unique compact-word match to restore spaces that
// the native binding folded into one word. It only changes a word when the
// source text has the same non-whitespace rune sequence and supplies an
// internal space, so punctuation and glyph content continue to come from the
// source PDF rather than a fixture-specific correction.
func repairSourceWordSpacing(lines []TextLine, sourceText string) int {
	sourceRunes := []rune(sourceText)
	compactSource := make([]rune, 0, len(sourceRunes))
	positions := make([]int, 0, len(sourceRunes))
	for index, character := range sourceRunes {
		if unicode.IsSpace(character) {
			continue
		}
		compactSource = append(compactSource, character)
		positions = append(positions, index)
	}
	if len(compactSource) == 0 {
		return 0
	}

	repaired := 0
	for lineIndex := range lines {
		line := &lines[lineIndex]
		changed := false
		words := make([]Word, 0, len(line.Words))
		for _, word := range line.Words {
			wordCompact := compactRunes([]rune(word.Text))
			if len(wordCompact) < 8 {
				words = append(words, word)
				continue
			}

			start, matches := uniqueRuneSubstring(compactSource, wordCompact)
			if matches != 1 {
				words = append(words, word)
				continue
			}
			sourceWord := sourceWordSlice(sourceRunes, positions, start, start+len(wordCompact))
			parts := strings.Fields(sourceWord)
			if len(parts) > 1 && strings.Join(parts, "") == string(wordCompact) {
				chunks, ok := splitWordAtSourceSpaces(word, parts)
				if ok {
					words = append(words, chunks...)
					repaired++
					changed = true
					continue
				}
			}
			words = append(words, word)
		}
		if changed {
			line.Words = words
			line.Sync()
		}
	}
	return repaired
}

func compactRunes(text []rune) []rune {
	compact := make([]rune, 0, len(text))
	for _, character := range text {
		if !unicode.IsSpace(character) {
			compact = append(compact, character)
		}
	}
	return compact
}

func uniqueRuneSubstring(haystack, needle []rune) (int, int) {
	if len(needle) == 0 || len(needle) > len(haystack) {
		return 0, 0
	}
	haystackText, needleText := string(haystack), string(needle)
	first := strings.Index(haystackText, needleText)
	if first < 0 {
		return -1, 0
	}
	if strings.Index(haystackText[first+1:], needleText) >= 0 {
		return -1, 2
	}
	return utf8.RuneCountInString(haystackText[:first]), 1
}

func sourceWordSlice(sourceRunes []rune, positions []int, start, end int) string {
	if start < 0 || end <= start || end > len(positions) {
		return ""
	}
	first, last := positions[start], positions[end-1]
	for _, character := range sourceRunes[first : last+1] {
		if character == '\n' || character == '\r' {
			return ""
		}
	}
	return string(sourceRunes[first : last+1])
}

func splitWordAtSourceSpaces(word Word, parts []string) ([]Word, bool) {
	wordRunes := []rune(word.Text)
	if len(word.Chars) != len(wordRunes) || charsText(word.Chars) != word.Text {
		return nil, false
	}
	words := make([]Word, 0, len(parts))
	characterOffset := 0
	for _, part := range parts {
		count := len([]rune(part))
		if count == 0 || characterOffset+count > len(word.Chars) {
			return nil, false
		}
		chars := append([]TextChar(nil), word.Chars[characterOffset:characterOffset+count]...)
		chunk := WordFromChars(chars)
		chunk.HasReplacementGlyph = word.HasReplacementGlyph
		chunk.DominantFont = word.DominantFont
		chunk.IsBold = word.IsBold || chunk.IsBold
		chunk.IsItalic = word.IsItalic || chunk.IsItalic
		chunk.MCID = word.MCID
		chunk.Sequence = chars[0].Sequence
		chunk.PageRotationApplied = word.PageRotationApplied
		words = append(words, chunk)
		characterOffset += count
	}
	if characterOffset != len(word.Chars) {
		return nil, false
	}
	return words, true
}

type positionedSourceGlyph struct {
	text string
	box  Rect
	dir  float64
	seq  int
}

func recoveredWordFromSourceGlyphs(page sourcepdf.Page, line TextLine, word Word) (string, bool) {
	if word.BBox.Width <= 0 || line.BBox.Height <= 0 {
		return "", false
	}
	var bestText string
	bestScore := math.Inf(1)
	ambiguous := false
	flips := []bool{false}
	if page.MediaBox.MaxY > page.MediaBox.MinY {
		flips = append(flips, true)
	}
	for _, flipY := range flips {
		glyphs := make([]positionedSourceGlyph, 0)
		totalDistance := 0.0
		for sequence, glyph := range page.Glyphs {
			text := strings.TrimSpace(glyph.Text)
			if text == "" || strings.ContainsRune(text, '\uFFFD') || strings.ContainsAny(text, "\r\n") {
				continue
			}
			box := sourceGlyphBox(glyph, page.MediaBox, flipY)
			centerX := float64(box.X + box.Width/2)
			centerY := float64(box.Y + box.Height/2)
			wordX := float64(word.BBox.X + word.BBox.Width/2)
			lineY := float64(line.BBox.Y + line.BBox.Height/2)
			// Keep the horizontal match close to the native word bounds so an
			// adjacent word's first or last glyph cannot be mistaken for a lost
			// character in this word.
			xPad := 0.5
			yPad := math.Max(1, float64(line.BBox.Height)*0.25)
			if centerX < float64(word.BBox.X)-xPad || centerX > float64(word.BBox.Right())+xPad ||
				centerY < float64(line.BBox.Y)-yPad || centerY > float64(line.BBox.Bottom())+yPad {
				continue
			}
			xDistance := math.Max(0, math.Abs(centerX-wordX)-float64(word.BBox.Width)/2)
			yDistance := math.Max(0, math.Abs(centerY-lineY)-float64(line.BBox.Height)/2)
			totalDistance += xDistance + yDistance
			glyphs = append(glyphs, positionedSourceGlyph{text: text, box: box, dir: glyph.Direction.X, seq: sequence})
		}
		if len(glyphs) == 0 {
			continue
		}
		sort.SliceStable(glyphs, func(left, right int) bool {
			if glyphs[left].box.X != glyphs[right].box.X {
				if glyphs[left].dir < 0 {
					return glyphs[left].box.X > glyphs[right].box.X
				}
				return glyphs[left].box.X < glyphs[right].box.X
			}
			return glyphs[left].seq < glyphs[right].seq
		})
		var text strings.Builder
		for _, glyph := range glyphs {
			text.WriteString(glyph.text)
		}
		candidate := text.String()
		if !compatibleRecoveredWord(word.Text, candidate, word.HasReplacementGlyph) {
			continue
		}
		if totalDistance < bestScore {
			bestText, bestScore, ambiguous = candidate, totalDistance, false
		} else if candidate != bestText && math.Abs(totalDistance-bestScore) < 0.5 {
			ambiguous = true
		}
	}
	return bestText, bestText != "" && !ambiguous
}

func sourceGlyphBox(glyph sourcepdf.Glyph, media sourcepdf.Rect, flipY bool) Rect {
	quad := glyph.Quad()
	left, right := quad[0].X, quad[0].X
	top, bottom := quad[0].Y, quad[0].Y
	for _, point := range quad[1:] {
		left = math.Min(left, point.X)
		right = math.Max(right, point.X)
		top = math.Min(top, point.Y)
		bottom = math.Max(bottom, point.Y)
	}
	if flipY {
		top, bottom = media.MinY+media.MaxY-bottom, media.MinY+media.MaxY-top
	}
	return NewRect(float32(left), float32(top), float32(right-left), float32(bottom-top))
}

func compatibleRecoveredWord(original, recovered string, hasReplacementGlyph bool) bool {
	if original == "" || recovered == "" || strings.ContainsRune(recovered, '\uFFFD') || strings.ContainsAny(recovered, " \t\r\n") {
		return false
	}
	originalRunes := []rune(original)
	recoveredRunes := []rune(recovered)
	cleanOriginal := []rune(strings.ReplaceAll(original, "\uFFFD", ""))
	if len(recoveredRunes) <= len(cleanOriginal) || len(recoveredRunes)-len(cleanOriginal) > max(12, len(cleanOriginal)/2) {
		return false
	}
	if !runesAreSubsequence(cleanOriginal, recoveredRunes) {
		return false
	}
	if hasReplacementGlyph {
		return true
	}
	if len(cleanOriginal) < 6 || hasRepeatedEdgePunctuation(originalRunes, recoveredRunes) {
		return false
	}
	firstReplacement, lastReplacement := -1, -1
	for index, character := range originalRunes {
		if character == '\uFFFD' {
			if firstReplacement < 0 {
				firstReplacement = index
			}
			lastReplacement = index
		}
	}
	if firstReplacement >= 0 {
		prefix := string(originalRunes[:firstReplacement])
		suffix := string(originalRunes[lastReplacement+1:])
		return strings.HasPrefix(recovered, prefix) && strings.HasSuffix(recovered, suffix)
	}
	prefixLength := commonRunePrefix(originalRunes, recoveredRunes)
	suffixLength := commonRuneSuffix(originalRunes, recoveredRunes, prefixLength)
	return prefixLength+suffixLength >= 6 && (prefixLength >= 3 || suffixLength >= 3)
}

func hasRepeatedEdgePunctuation(original, recovered []rune) bool {
	if len(recovered) <= len(original) {
		return false
	}
	if strings.HasPrefix(string(recovered), string(original)) {
		edge := original[len(original)-1]
		if unicode.IsPunct(edge) && allRunesEqual(recovered[len(original):], edge) {
			return true
		}
	}
	if strings.HasSuffix(string(recovered), string(original)) {
		edge := original[0]
		if unicode.IsPunct(edge) && allRunesEqual(recovered[:len(recovered)-len(original)], edge) {
			return true
		}
	}
	return false
}

func allRunesEqual(text []rune, expected rune) bool {
	if len(text) == 0 {
		return false
	}
	for _, character := range text {
		if character != expected {
			return false
		}
	}
	return true
}

func runesAreSubsequence(needle, haystack []rune) bool {
	index := 0
	for _, character := range haystack {
		if index < len(needle) && needle[index] == character {
			index++
		}
	}
	return index == len(needle)
}

func commonRunePrefix(left, right []rune) int {
	length := 0
	for length < len(left) && length < len(right) && left[length] == right[length] {
		length++
	}
	return length
}

func commonRuneSuffix(left, right []rune, prefixLength int) int {
	length := 0
	for length < len(left)-prefixLength && length < len(right)-prefixLength && left[len(left)-1-length] == right[len(right)-1-length] {
		length++
	}
	return length
}

func normalizeRecoveryWhitespace(text string) string {
	var normalized strings.Builder
	space := false
	for _, character := range text {
		if unicode.IsSpace(character) {
			space = normalized.Len() > 0
			continue
		}
		if space {
			normalized.WriteByte(' ')
			space = false
		}
		normalized.WriteRune(character)
	}
	return normalized.String()
}
