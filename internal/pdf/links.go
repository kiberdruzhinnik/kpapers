package pdf

import (
	"regexp"
	"sort"
	"strings"
)

var sourceURLPattern = regexp.MustCompile(`(?i)[a-z0-9][a-z0-9.-]*\.[a-z]{2,}/[a-z0-9._~:/?#@!$&*+,;=%-]+`)

// LinkAnnotation is the small portion of pdf_oxide's annotation record used
// by the page-text repair pass.
type LinkAnnotation struct {
	URI  string
	Rect Rect
}

// repairPageText rejoins split decimals only when neither word is covered by
// a link, then repairs URLs whose visible text wraps across two lines.
func repairPageText(lines []TextLine, annotations []LinkAnnotation) {
	targets := make(map[string][][4]float64)
	for _, annotation := range annotations {
		if !validLinkURI(annotation.URI) {
			continue
		}
		box := annotation.Rect
		targets[annotation.URI] = append(targets[annotation.URI], [4]float64{
			float64(box.X), float64(box.Y),
			float64(box.X + box.Width), float64(box.Y + box.Height),
		})
	}

	rejoinSplitDecimals(lines, func(box Rect) bool {
		for _, rects := range targets {
			for _, rect := range rects {
				if rectContains(rect, box) {
					return true
				}
			}
		}
		return false
	})
	repairWrappedURLs(lines, targets)
}

func validLinkURI(uri string) bool {
	if len(uri) == 0 || len(uri) > 2048 {
		return false
	}
	for index := 0; index < len(uri); index++ {
		if uri[index] < 0x21 || uri[index] > 0x7e {
			return false
		}
	}
	return true
}

func repairWrappedURLs(lines []TextLine, targets map[string][][4]float64) {
	keys := make([]string, 0, len(targets))
	for uri := range targets {
		keys = append(keys, uri)
	}
	sort.Strings(keys)
	for _, uri := range keys {
		rects := targets[uri]
		if tryRepairAnnotatedURL(lines, uri, rects) {
			continue
		}
		if tryRepairWrappedURL(lines, uri, rects) {
			continue
		}
		if !hasDifferentLinkRows(rects) {
			tryRepairInlineURL(lines, uri, rects)
			continue
		}

		// Try splitting words at annotation boundaries on a deep copy. Only
		// commit the split after the URL itself passes the repair checks.
		candidate := cloneTextLines(lines)
		for lineIndex := range candidate {
			line := &candidate[lineIndex]
			words := line.Words
			line.Words = make([]Word, 0, len(words))
			for _, word := range words {
				inside := func(character TextChar) bool {
					for _, rect := range rects {
						if rectContains(rect, character.BBox) {
							return true
						}
					}
					return false
				}
				if charsText(word.Chars) == word.Text && wordHasLinkBoundary(word, inside) {
					line.Words = append(line.Words, splitWordByLinkMembership(word, inside)...)
				} else {
					line.Words = append(line.Words, word)
				}
			}
			line.Sync()
		}
		if tryRepairWrappedURL(candidate, uri, rects) {
			for lineIndex := range lines {
				if lines[lineIndex].Text != candidate[lineIndex].Text {
					lines[lineIndex] = candidate[lineIndex]
				}
			}
		}
	}
}

// repairWrappedURLsFromMarkdownTargets is a last-resort repair for a native
// Markdown destination that independently matches positioned text fragments.
func repairWrappedURLsFromMarkdownTargets(lines []TextLine, markdown string) {
	targets := markdownLinkTargets(markdown)
	for _, uri := range targets {
		if repairWrappedURLFromTarget(lines, uri) {
			return
		}
	}
}

// repairWrappedURLsFromSourceText uses URL text decoded from the original PDF
// glyph stream, rather than a hyperlink annotation or native Markdown target.
func repairWrappedURLsFromSourceText(lines []TextLine, sourceText string) int {
	repaired := 0
	for _, uri := range sourceTextURLTargets(sourceText) {
		if repairWrappedURLFromTarget(lines, uri) {
			repaired++
		}
	}
	return repaired
}

func sourceTextURLTargets(sourceText string) []string {
	seen := make(map[string]struct{})
	lines := strings.Split(sourceText, "\n")
	for lineIndex, line := range lines {
		for _, match := range sourceURLPattern.FindAllStringIndex(line, -1) {
			candidate := line[match[0]:match[1]]
			if strings.HasSuffix(candidate, "-") {
				for nextLine := lineIndex + 1; nextLine < len(lines) && nextLine <= lineIndex+2; nextLine++ {
					fields := strings.Fields(lines[nextLine])
					if len(fields) == 0 {
						break
					}
					continuation := strings.TrimLeft(fields[0], "(<[\"'`")
					if continuation == "" {
						break
					}
					candidate += continuation
					if !strings.HasSuffix(candidate, "-") {
						break
					}
				}
			}
			candidate = strings.TrimRight(candidate, ")]}>.,;:!?\"'` ")
			uri := "https://" + candidate
			if validLinkURI(uri) {
				seen[uri] = struct{}{}
			}
		}
	}
	targets := make([]string, 0, len(seen))
	for target := range seen {
		targets = append(targets, target)
	}
	sort.Strings(targets)
	return targets
}

func repairWrappedURLFromTarget(lines []TextLine, uri string) bool {
	for lineIndex := 0; lineIndex+1 < len(lines); lineIndex++ {
		upper := lines[lineIndex]
		lower := lines[lineIndex+1]
		if len(upper.Words) == 0 || len(lower.Words) == 0 {
			continue
		}
		for start := range upper.Words {
			left := joinedWords(upper, wordRange{start: start, end: len(upper.Words)})
			if !strings.HasSuffix(left, "-") {
				continue
			}
			for end := 1; end <= len(lower.Words); end++ {
				right := joinedWords(lower, wordRange{start: 0, end: end})
				display, ok := correctedURL(uri, left, right)
				if !ok {
					continue
				}

				combined := left + right
				leading := combined[:len(combined)-len(strings.TrimLeft(combined, "(<[\"'` "))]
				trailing := combined[len(strings.TrimRight(combined, ")]}>.,;:!?\"'` ")):]
				replaceWords(&lines[lineIndex], wordRange{start: start, end: len(upper.Words)}, leading+display+trailing)
				lowerBBox := lines[lineIndex+1].BBox
				lines[lineIndex+1].Words = lines[lineIndex+1].Words[end:]
				syncLineText(&lines[lineIndex+1])
				lines[lineIndex+1].BBox = lowerBBox
				return true
			}
		}
	}
	return false
}

func markdownLinkTargets(markdown string) []string {
	seen := make(map[string]struct{})
	for offset := 0; offset < len(markdown); {
		linkStart := strings.Index(markdown[offset:], "](")
		if linkStart < 0 {
			break
		}
		destinationStart := offset + linkStart + 2
		target, next, ok := markdownLinkDestination(markdown, destinationStart)
		if ok && validLinkURI(target) && (strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://")) {
			seen[target] = struct{}{}
		}
		if next <= destinationStart {
			offset = destinationStart + 1
		} else {
			offset = next
		}
	}
	targets := make([]string, 0, len(seen))
	for target := range seen {
		targets = append(targets, target)
	}
	sort.Strings(targets)
	return targets
}

func markdownLinkDestination(markdown string, start int) (string, int, bool) {
	for start < len(markdown) && (markdown[start] == ' ' || markdown[start] == '\t' || markdown[start] == '\r' || markdown[start] == '\n') {
		start++
	}
	if start == len(markdown) {
		return "", start, false
	}
	var target strings.Builder
	if markdown[start] == '<' {
		for index := start + 1; index < len(markdown); index++ {
			switch markdown[index] {
			case '\\':
				if index+1 == len(markdown) {
					return "", index + 1, false
				}
				index++
				target.WriteByte(markdown[index])
			case '>':
				return target.String(), index + 1, true
			case '\r', '\n':
				return "", index + 1, false
			default:
				target.WriteByte(markdown[index])
			}
		}
		return "", len(markdown), false
	}

	depth := 0
	for index := start; index < len(markdown); index++ {
		switch markdown[index] {
		case '\\':
			if index+1 == len(markdown) {
				return "", index + 1, false
			}
			index++
			target.WriteByte(markdown[index])
		case '(':
			depth++
			target.WriteByte(markdown[index])
		case ')':
			if depth == 0 {
				return target.String(), index + 1, true
			}
			depth--
			target.WriteByte(markdown[index])
		case ' ', '\t', '\r', '\n':
			if depth == 0 {
				return target.String(), index, target.Len() > 0
			}
			target.WriteByte(markdown[index])
		default:
			target.WriteByte(markdown[index])
		}
	}
	return "", len(markdown), false
}

func tryRepairAnnotatedURL(lines []TextLine, uri string, rects [][4]float64) bool {
	type linkedRange struct {
		line  int
		words wordRange
	}
	linked := make([]linkedRange, 0, 2)
	var visible strings.Builder
	for lineIndex, line := range lines {
		selected, ok := linkedWordRange(line.Words, rects)
		if !ok {
			continue
		}
		part := joinedWords(line, selected)
		visible.WriteString(part)
		linked = append(linked, linkedRange{line: lineIndex, words: selected})
	}
	if len(linked) == 0 {
		return false
	}

	display := uri
	if !strings.Contains(visible.String(), "://") {
		display = strings.TrimPrefix(strings.TrimPrefix(uri, "https://"), "http://")
	}
	if !matchesAnnotatedURL(visible.String(), display) {
		return false
	}

	combined := visible.String()
	leading := combined[:len(combined)-len(strings.TrimLeft(combined, "(<[\"'` "))]
	trailing := combined[len(strings.TrimRight(combined, ")]}>.,;:!?\"'` ")):]
	first := linked[0]
	firstLine := &lines[first.line]
	replaceWords(firstLine, first.words, leading+display+trailing)
	for _, item := range linked[1:] {
		line := &lines[item.line]
		line.Words = append(line.Words[:item.words.start], line.Words[item.words.end:]...)
		syncLineText(line)
	}
	return true
}

func tryRepairInlineURL(lines []TextLine, uri string, rects [][4]float64) bool {
	for lineIndex := range lines {
		line := &lines[lineIndex]
		selected, ok := linkedWordRange(line.Words, rects)
		if !ok {
			continue
		}
		visible := joinedWords(*line, selected)
		display := uri
		if !strings.Contains(visible, "://") {
			display = strings.TrimPrefix(strings.TrimPrefix(uri, "https://"), "http://")
		}
		if !matchesAnnotatedURL(visible, display) {
			continue
		}
		leading := visible[:len(visible)-len(strings.TrimLeft(visible, "(<[\"'` "))]
		trailing := visible[len(strings.TrimRight(visible, ")]}>.,;:!?\"'` ")):]
		replaceWords(line, selected, leading+display+trailing)
		return true
	}
	return false
}

func linkedWordRange(words []Word, rects [][4]float64) (wordRange, bool) {
	selected := wordRange{start: len(words), end: 0}
	for wordIndex, word := range words {
		if wordCoveredByLink(word, rects) {
			selected.start = min(selected.start, wordIndex)
			selected.end = max(selected.end, wordIndex+1)
		}
	}
	if selected.start == len(words) {
		return wordRange{}, false
	}
	for wordIndex := selected.start; wordIndex < selected.end; wordIndex++ {
		if !wordCoveredByLink(words[wordIndex], rects) {
			return wordRange{}, false
		}
	}
	return selected, true
}

func wordCoveredByLink(word Word, rects [][4]float64) bool {
	for _, rect := range rects {
		if rectContains(rect, word.BBox) {
			return true
		}
	}
	return false
}

func matchesAnnotatedURL(visible, target string) bool {
	visibleHost := annotatedURLHost(visible)
	targetHost := annotatedURLHost(target)
	if visibleHost == "" || targetHost == "" || commonSuffixLength(visibleHost, targetHost) < 4 {
		return false
	}
	visibleText := strings.ToLower(asciiAlphaNumeric(visible))
	targetText := strings.ToLower(asciiAlphaNumeric(target))
	if len(visibleText) < 8 || len(targetText) < len(visibleText) || len(targetText)-len(visibleText) > 8 {
		return false
	}
	for visibleIndex, targetIndex := 0, 0; visibleIndex < len(visibleText); visibleIndex++ {
		for targetIndex < len(targetText) && targetText[targetIndex] != visibleText[visibleIndex] {
			targetIndex++
		}
		if targetIndex == len(targetText) {
			return false
		}
		targetIndex++
	}
	return true
}

func annotatedURLHost(text string) string {
	text = strings.TrimSpace(text)
	if separator := strings.Index(text, "://"); separator >= 0 {
		text = text[separator+3:]
	}
	host := strings.SplitN(text, "/", 2)[0]
	if separator := strings.IndexAny(host, "?#"); separator >= 0 {
		host = host[:separator]
	}
	return strings.Trim(strings.ToLower(host), "(<[\"'` )]}>.,;:!?")
}

func commonSuffixLength(left, right string) int {
	count := 0
	for leftIndex, rightIndex := len(left)-1, len(right)-1; leftIndex >= 0 && rightIndex >= 0 && left[leftIndex] == right[rightIndex]; leftIndex, rightIndex = leftIndex-1, rightIndex-1 {
		count++
	}
	return count
}

func cloneTextLines(lines []TextLine) []TextLine {
	cloned := make([]TextLine, len(lines))
	for lineIndex, line := range lines {
		cloned[lineIndex] = line
		cloned[lineIndex].Words = make([]Word, len(line.Words))
		for wordIndex, word := range line.Words {
			cloned[lineIndex].Words[wordIndex] = word
			cloned[lineIndex].Words[wordIndex].Chars = append([]TextChar(nil), word.Chars...)
		}
	}
	return cloned
}

func hasDifferentLinkRows(rects [][4]float64) bool {
	for index := 1; index < len(rects); index++ {
		if rects[index-1][1] != rects[index][1] {
			return true
		}
	}
	return false
}

func wordHasLinkBoundary(word Word, inside func(TextChar) bool) bool {
	for index := 1; index < len(word.Chars); index++ {
		if inside(word.Chars[index-1]) != inside(word.Chars[index]) {
			return true
		}
	}
	return false
}

func splitWordByLinkMembership(word Word, inside func(TextChar) bool) []Word {
	words := make([]Word, 0, 2)
	for start := 0; start < len(word.Chars); {
		end := start + 1
		member := inside(word.Chars[start])
		for end < len(word.Chars) && inside(word.Chars[end]) == member {
			end++
		}
		words = append(words, WordFromChars(word.Chars[start:end]))
		start = end
	}
	return words
}

func tryRepairWrappedURL(lines []TextLine, uri string, rects [][4]float64) bool {
	first, upper, lower, ok := wrappedWordRanges(lines, rects)
	if !ok {
		return false
	}
	left := joinedWords(lines[first], upper)
	right := joinedWords(lines[first+1], lower)
	target, ok := correctedURL(uri, left, right)
	if !ok {
		return false
	}
	if lower.end >= len(lines[first+1].Words) {
		return false
	}
	punctuation := lines[first+1].Words[lower.end].Text
	if !onlyTrailingURLPunctuation(punctuation) {
		return false
	}

	replaceWords(&lines[first], upper, target+punctuation)
	lines[first+1].Words = lines[first+1].Words[lower.end+1:]
	syncLineText(&lines[first+1])
	return true
}

type wordRange struct {
	start int
	end   int
}

func wrappedWordRanges(lines []TextLine, rects [][4]float64) (int, wordRange, wordRange, bool) {
	hits := make(map[int]wordRange)
	for _, rect := range rects {
		for lineIndex, line := range lines {
			for wordIndex, word := range line.Words {
				if !rectContains(rect, word.BBox) {
					continue
				}
				hit, found := hits[lineIndex]
				if !found {
					hit = wordRange{start: wordIndex, end: wordIndex}
				}
				hit.start = min(hit.start, wordIndex)
				hit.end = max(hit.end, wordIndex+1)
				hits[lineIndex] = hit
			}
		}
	}
	lineIndexes := make([]int, 0, len(hits))
	for lineIndex := range hits {
		lineIndexes = append(lineIndexes, lineIndex)
	}
	sort.Ints(lineIndexes)
	if len(lineIndexes) != 2 {
		return 0, wordRange{}, wordRange{}, false
	}
	first, second := lineIndexes[0], lineIndexes[1]
	upper, lower := hits[first], hits[second]
	if second != first+1 || upper.end != len(lines[first].Words) || lower.start != 0 {
		return 0, wordRange{}, wordRange{}, false
	}
	return first, upper, lower, true
}

func joinedWords(line TextLine, selected wordRange) string {
	var text strings.Builder
	for _, word := range line.Words[selected.start:selected.end] {
		text.WriteString(word.Text)
	}
	return text.String()
}

func correctedURL(uri, left, right string) (string, bool) {
	bare := strings.TrimPrefix(uri, "https://")
	if bare == uri {
		bare = strings.TrimPrefix(uri, "http://")
		if bare == uri {
			return "", false
		}
	}
	target := bare
	if strings.Contains(left, "://") {
		target = uri
	}
	host, _, found := strings.Cut(bare, "/")
	if !found {
		return "", false
	}
	dot := strings.IndexByte(host, '.')
	if dot < 0 {
		return "", false
	}
	visibleBare := strings.TrimPrefix(left, "https://")
	if visibleBare == left {
		visibleBare = strings.TrimPrefix(left, "http://")
	}
	_, visiblePath, found := strings.Cut(visibleBare, "/")
	if !found || !strings.Contains(left, host[dot:]) || len(visiblePath) < 8 || !strings.HasSuffix(left, "-") {
		return "", false
	}
	pathStart := strings.Index(target, visiblePath)
	if pathStart < 0 {
		return "", false
	}
	split := pathStart + len(visiblePath)
	prefix, suffix := target[:split], target[split:]
	remaining := asciiAlphaNumeric(suffix)
	visible := asciiAlphaNumeric(right)
	if len(remaining) < len(visible) || len(remaining)-len(visible) > 5 {
		return "", false
	}
	position := 0
	for index := 0; index < len(visible); index++ {
		for position < len(remaining) && remaining[position] != visible[index] {
			position++
		}
		if position == len(remaining) {
			return "", false
		}
		position++
	}
	skipped := len(prefix) - len(left)
	return target, skipped >= 0 && skipped <= 8 && strings.HasSuffix(prefix, left) && (prefix != left || suffix != right)
}

func asciiAlphaNumeric(text string) string {
	filtered := make([]byte, 0, len(text))
	for index := 0; index < len(text); index++ {
		character := text[index]
		if (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') || (character >= '0' && character <= '9') {
			filtered = append(filtered, character)
		}
	}
	return string(filtered)
}

func onlyTrailingURLPunctuation(text string) bool {
	for _, character := range text {
		if character != ')' && character != ']' && character != ',' && character != '.' && character != ';' {
			return false
		}
	}
	return true
}

func rectContains(rect [4]float64, box Rect) bool {
	x := float64(box.X + box.Width/2)
	y := float64(box.Y)
	return rect[0] <= x && x <= rect[2] && rect[1] <= y && y <= rect[3]
}

func replaceWords(line *TextLine, selected wordRange, text string) {
	right := line.Words[selected.end-1].BBox.Right()
	word := &line.Words[selected.start]
	word.BBox.Width = right - word.BBox.X
	word.Text = text
	runeCount := len([]rune(text))
	if runeCount > 0 {
		width := word.BBox.Width / float32(runeCount)
		word.Chars = make([]TextChar, 0, runeCount)
		for _, character := range text {
			glyph := TextChar{
				Char:       character,
				BBox:       NewRect(word.BBox.X+float32(len(word.Chars))*width, word.BBox.Y, width, word.BBox.Height),
				FontName:   word.DominantFont,
				FontSize:   word.AvgFontSize,
				FontWeight: boolFontWeight(word.IsBold),
				IsItalic:   word.IsItalic,
				Synthetic:  true,
			}
			word.Chars = append(word.Chars, glyph)
		}
	}
	line.Words = append(line.Words[:selected.start+1], line.Words[selected.end:]...)
	syncLineText(line)
}

func syncLineText(line *TextLine) {
	line.Sync()
}
