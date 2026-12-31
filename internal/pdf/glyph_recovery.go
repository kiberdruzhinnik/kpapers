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

	sourcepdf "github.com/giraffesyo/pdf"
)

type nativeTextRecovery struct {
	once      sync.Once
	document  *sourcepdf.Document
	err       error
	recovered atomic.Int64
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
	pageText := normalizeRecoveryWhitespace(page.Text())
	repaired := 0
	for lineIndex := range lines {
		for wordIndex := 0; wordIndex < len(lines[lineIndex].Words); wordIndex++ {
			word := lines[lineIndex].Words[wordIndex]
			candidate, ok := recoveredWordFromSourceGlyphs(page, lines[lineIndex], word)
			if !ok || candidate == word.Text || !strings.Contains(pageText, candidate) {
				continue
			}
			replaceWords(&lines[lineIndex], wordRange{start: wordIndex, end: wordIndex + 1}, candidate)
			repaired++
		}
	}
	repaired += repairWrappedURLsFromSourceText(lines, page.Text())
	recovery.recovered.Add(int64(repaired))
	return repaired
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
			xPad := math.Max(1, float64(word.AvgFontSize)*0.18)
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
	return prefixLength+suffixLength >= min(6, len(originalRunes)) && (prefixLength >= 2 || suffixLength >= 2)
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
