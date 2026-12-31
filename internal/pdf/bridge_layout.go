package pdf

import (
	"math"
	"sort"
	"strings"
)

type FontStyle struct {
	Bold   bool
	Italic bool
}

type PageConsistency struct {
	LineCount           int
	ExpectedWords       int
	OutputWords         int
	WordCountMismatches int
	SourceCharacters    int
	OutputCharacters    int
	FallbackLineCount   int
	FallbackWordCount   int
	MissingCharacters   int
}

type PageLayout struct {
	Index       int
	Lines       []TextLine
	FontStyles  map[string]FontStyle
	Consistency PageConsistency
}

type nativeLineRecord struct {
	Text  string
	BBox  Rect
	Words int
}

type nativeWordRecord struct {
	Text            string
	BBox            Rect
	FontName        string
	FontSize        float32
	Bold            bool
	Sequence        uint64
	RotationDegrees float32
}

type nativeCharRecord struct {
	Char            rune
	BBox            Rect
	FontName        string
	FontSize        float32
	Synthetic       bool
	Sequence        uint64
	RotationDegrees float32
	Ascent          float32
	Descent         float32
	RenderedAdvance float32
	Color           [3]float32
	StrokeColor     *[3]float32
	RenderMode      uint8
}

func buildPageLayout(index int, lineRecords []nativeLineRecord, wordRecords []nativeWordRecord, charRecords []nativeCharRecord, styles map[string]FontStyle) PageLayout {
	lines := make([]nativeLineRecord, len(lineRecords))
	copy(lines, lineRecords)
	words := make([]nativeWordRecord, len(wordRecords))
	copy(words, wordRecords)
	if len(lines) == 0 {
		for _, word := range words {
			lines = append(lines, nativeLineRecord{Text: word.Text, BBox: word.BBox, Words: 1})
		}
	}

	lineWords := make([][]int, len(lines))
	for wordIndex, word := range words {
		if len(lines) == 0 {
			break
		}
		lineIndex := bestLineForRect(word.BBox, lines)
		lineWords[lineIndex] = append(lineWords[lineIndex], wordIndex)
	}

	wordChars := make([][]nativeCharRecord, len(words))
	for _, character := range charRecords {
		if character.Char == ' ' || character.Char == '\t' || character.Char == '\n' || len(words) == 0 {
			continue
		}
		wordIndex := bestWordForRect(character.BBox, words)
		wordChars[wordIndex] = append(wordChars[wordIndex], character)
	}

	page := PageLayout{Index: index, Lines: make([]TextLine, 0, len(lines)), FontStyles: styles}
	for lineIndex, sourceLine := range lines {
		page.Consistency.LineCount++
		page.Consistency.ExpectedWords += sourceLine.Words
		page.Consistency.SourceCharacters += len([]rune(sourceLine.Text))
		fallbackWordCount := page.Consistency.FallbackWordCount
		line := buildTextLine(lineWords[lineIndex], words, wordChars, styles, &page.Consistency)
		if line.Text != sourceLine.Text {
			// Line text is the authoritative fallback when the binding's flat
			// word list cannot reconstruct the line. Preserve the word boundary
			// structure when its tokens still cover the native line text.
			page.Consistency.FallbackWordCount = fallbackWordCount
			if sourceLine.Text == "" {
				line = TextLineFromWords(nil)
			} else {
				line = buildTokenFallback(sourceLine, lineWords[lineIndex], words, wordChars, styles, &page.Consistency)
			}
			page.Consistency.FallbackLineCount++
		}
		page.Consistency.OutputWords += len(line.Words)
		if sourceLine.Words != len(line.Words) {
			page.Consistency.WordCountMismatches++
		}
		page.Consistency.OutputCharacters += len([]rune(line.Text))
		page.Lines = append(page.Lines, line)
	}
	page.Consistency.MissingCharacters = max(0, page.Consistency.SourceCharacters-page.Consistency.OutputCharacters)
	return page
}

func buildTextLine(indexes []int, records []nativeWordRecord, chars [][]nativeCharRecord, styles map[string]FontStyle, consistency *PageConsistency) TextLine {
	words := make([]Word, 0, len(indexes))
	for _, index := range indexes {
		word, synthetic := buildWord(records[index], chars[index], styles)
		if synthetic {
			consistency.FallbackWordCount++
		}
		if word.Text != "" {
			words = append(words, word)
		}
	}
	return TextLineFromWords(words)
}

func buildTokenFallback(source nativeLineRecord, indexes []int, records []nativeWordRecord, chars [][]nativeCharRecord, styles map[string]FontStyle, consistency *PageConsistency) TextLine {
	tokens := strings.Fields(source.Text)
	if len(tokens) == 0 || strings.Join(tokens, " ") != source.Text {
		consistency.FallbackWordCount++
		return TextLineFromWords([]Word{syntheticWord(source.Text, source.BBox, "", 0, styles)})
	}

	available := make(map[string][]int, len(indexes))
	for _, index := range indexes {
		available[records[index].Text] = append(available[records[index].Text], index)
	}
	lineWords := make([]Word, 0, len(tokens))
	for _, token := range tokens {
		wordIndexes := available[token]
		if len(wordIndexes) == 0 {
			consistency.FallbackWordCount++
			lineWords = append(lineWords, syntheticWord(token, tokenRect(source.BBox, tokens, len(lineWords)), "", 0, styles))
			continue
		}
		index := wordIndexes[0]
		available[token] = wordIndexes[1:]
		word, synthetic := buildWord(records[index], chars[index], styles)
		if synthetic {
			consistency.FallbackWordCount++
		}
		lineWords = append(lineWords, word)
	}
	return TextLineFromWords(lineWords)
}

func tokenRect(line Rect, tokens []string, tokenIndex int) Rect {
	totalRunes := 0
	for _, token := range tokens {
		totalRunes += len([]rune(token))
	}
	if totalRunes == 0 {
		return line
	}
	startRunes := 0
	for index := 0; index < tokenIndex; index++ {
		startRunes += len([]rune(tokens[index]))
	}
	width := line.Width / float32(totalRunes)
	return NewRect(line.X+float32(startRunes)*width, line.Y, float32(len([]rune(tokens[tokenIndex])))*width, line.Height)
}

func buildWord(record nativeWordRecord, characters []nativeCharRecord, styles map[string]FontStyle) (Word, bool) {
	fontStyle := fontStyleFor(record.FontName, styles)
	hasReplacementGlyph := false
	for _, character := range characters {
		if character.Char == '\uFFFD' {
			hasReplacementGlyph = true
			break
		}
	}
	sort.SliceStable(characters, func(left, right int) bool {
		if characters[left].Sequence != characters[right].Sequence {
			return characters[left].Sequence < characters[right].Sequence
		}
		return characters[left].BBox.X < characters[right].BBox.X
	})
	textChars := make([]TextChar, 0, len(characters))
	for _, character := range characters {
		style := fontStyleFor(character.FontName, styles)
		textChars = append(textChars, TextChar{
			Char:            character.Char,
			BBox:            character.BBox,
			FontName:        character.FontName,
			FontSize:        character.FontSize,
			FontWeight:      boolFontWeight(style.Bold || character.RenderMode == 2 || character.RenderMode == 6),
			IsItalic:        style.Italic,
			Color:           character.Color,
			StrokeColor:     character.StrokeColor,
			RenderMode:      character.RenderMode,
			Synthetic:       character.Synthetic,
			Sequence:        character.Sequence,
			RotationDegrees: character.RotationDegrees,
			RenderedAdvance: character.RenderedAdvance,
		})
	}
	usedSyntheticChars := charsText(textChars) != record.Text
	if usedSyntheticChars {
		textChars = syntheticCharacters(record.Text, record.BBox, record.FontName, record.FontSize, record.Bold || fontStyle.Bold, fontStyle.Italic)
	}
	word := WordFromChars(textChars)
	word.Text = record.Text
	word.HasReplacementGlyph = hasReplacementGlyph
	word.BBox = record.BBox
	word.DominantFont = record.FontName
	word.AvgFontSize = record.FontSize
	word.IsBold = record.Bold || fontStyle.Bold || word.IsBold
	word.IsItalic = fontStyle.Italic || word.IsItalic
	word.Sequence = record.Sequence
	word.RotationDegrees = record.RotationDegrees
	return word, usedSyntheticChars
}

func fontStyleFor(fontName string, styles map[string]FontStyle) FontStyle {
	style, found := styles[fontName]
	if found {
		return style
	}
	lowerName := strings.ToLower(fontName)
	style.Bold = strings.Contains(lowerName, "bold") || strings.Contains(lowerName, "semibold")
	style.Italic = strings.Contains(lowerName, "italic") || strings.Contains(lowerName, "oblique")
	return style
}

func syntheticWord(text string, box Rect, fontName string, fontSize float32, styles map[string]FontStyle) Word {
	style := styles[fontName]
	word := WordFromChars(syntheticCharacters(text, box, fontName, fontSize, style.Bold, style.Italic))
	word.Text = text
	word.BBox = box
	word.DominantFont = fontName
	word.AvgFontSize = fontSize
	return word
}

func syntheticCharacters(text string, box Rect, fontName string, fontSize float32, bold, italic bool) []TextChar {
	runes := []rune(text)
	if len(runes) == 0 {
		return nil
	}
	width := box.Width / float32(len(runes))
	chars := make([]TextChar, 0, len(runes))
	for index, char := range runes {
		chars = append(chars, TextChar{
			Char:       char,
			BBox:       NewRect(box.X+float32(index)*width, box.Y, width, box.Height),
			FontName:   fontName,
			FontSize:   fontSize,
			FontWeight: boolFontWeight(bold),
			IsItalic:   italic,
			Synthetic:  true,
		})
	}
	return chars
}

func boolFontWeight(bold bool) FontWeight {
	if bold {
		return FontWeightBold
	}
	return FontWeightNormal
}

func charsText(chars []TextChar) string {
	var text strings.Builder
	for _, character := range chars {
		text.WriteRune(character.Char)
	}
	return text.String()
}

func bestLineForRect(box Rect, lines []nativeLineRecord) int {
	bestIndex := 0
	bestOverlap := float32(-1)
	bestDistance := float32(math.MaxFloat32)
	for index, line := range lines {
		overlap := box.IntersectionArea(line.BBox)
		distance := verticalDistance(box, line.BBox)
		if overlap > bestOverlap || (overlap == bestOverlap && distance < bestDistance) {
			bestIndex, bestOverlap, bestDistance = index, overlap, distance
		}
	}
	return bestIndex
}

func bestWordForRect(box Rect, words []nativeWordRecord) int {
	bestIndex := 0
	bestOverlap := float32(-1)
	bestDistance := float32(math.MaxFloat32)
	for index, word := range words {
		overlap := box.IntersectionArea(word.BBox)
		distance := verticalDistance(box, word.BBox) + horizontalDistance(box, word.BBox)
		if overlap > bestOverlap || (overlap == bestOverlap && distance < bestDistance) {
			bestIndex, bestOverlap, bestDistance = index, overlap, distance
		}
	}
	return bestIndex
}

func verticalDistance(left, right Rect) float32 {
	if left.Bottom() < right.Top() {
		return right.Top() - left.Bottom()
	}
	if right.Bottom() < left.Top() {
		return left.Top() - right.Bottom()
	}
	return 0
}

func horizontalDistance(left, right Rect) float32 {
	if left.Right() < right.Left() {
		return right.Left() - left.Right()
	}
	if right.Right() < left.Left() {
		return left.Left() - right.Right()
	}
	return 0
}
