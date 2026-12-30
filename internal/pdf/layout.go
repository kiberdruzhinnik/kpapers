package pdf

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

var proseAbbreviations = []string{"ув.", "т. д.", "т. п.", "т. е."}

func markLinesWithQuoteRules(lines []StyledLine, rules []Rect) {
	for index := range lines {
		line := &lines[index]
		lineTop := line.Y + line.Size
		for _, rule := range rules {
			if line.Left >= rule.X+rule.Width-1 && line.Y <= rule.Y+rule.Height && lineTop >= rule.Y {
				line.QuoteMember = true
				break
			}
		}
	}
}

func rejoinSplitDecimals(lines []TextLine, isLinked func(Rect) bool) {
	if isLinked == nil {
		isLinked = func(Rect) bool { return false }
	}
	for lineIndex := range lines {
		line := &lines[lineIndex]
		changed := false
		for index := 0; index+1 < len(line.Words); index++ {
			if !decimalGap(line.Words, index) || urlContextBefore(line.Words, index) || isLinked(line.Words[index].BBox) || isLinked(line.Words[index+1].BBox) {
				continue
			}
			right := line.Words[index+1]
			line.Words = append(line.Words[:index+1], line.Words[index+2:]...)
			left := &line.Words[index]
			end := left.BBox.Right()
			if len(left.Chars) > 0 {
				dot := left.Chars[len(left.Chars)-1]
				dot.Char = '.'
				dot.Synthetic = true
				dot.BBox.X = end
				dot.BBox.Width = right.BBox.X - end
				left.Chars = append(left.Chars, dot)
				left.Chars = append(left.Chars, right.Chars...)
			}
			left.Text += "." + right.Text
			if charsText(left.Chars) != left.Text {
				left.Chars = nil
			}
			left.BBox = left.BBox.Union(right.BBox)
			changed = true
		}
		if changed {
			line.Sync()
		}
	}
}

func urlContextBefore(words []Word, index int) bool {
	if index <= 0 || wideWordGap(words[index-1], words[index]) {
		return false
	}
	for previous := index - 1; previous >= 0; previous-- {
		if looksLikeURLToken(words[previous].Text) {
			return true
		}
		if previous > 0 && wideWordGap(words[previous-1], words[previous]) {
			return false
		}
	}
	return false
}

func wideWordGap(left, right Word) bool {
	gap := right.BBox.X - left.BBox.Right()
	fontSize := max(min(left.AvgFontSize, right.AvgFontSize), 1)
	return gap > fontSize*1.5
}

func looksLikeURLToken(text string) bool {
	text = strings.Trim(strings.ToLower(text), "(<[\"'` ")
	if strings.Contains(text, "://") || strings.HasPrefix(text, "www.") {
		return true
	}
	host := strings.SplitN(text, "/", 2)[0]
	host = strings.TrimRight(host, ".,;:!?)]}\"'")
	host = strings.SplitN(host, ":", 2)[0]
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	tld := labels[len(labels)-1]
	if len(tld) < 2 {
		return false
	}
	for _, character := range tld {
		if character < 'a' || character > 'z' {
			return false
		}
	}
	return true
}

func decimalGap(words []Word, index int) bool {
	left, right := words[index], words[index+1]
	size, otherSize := left.AvgFontSize, right.AvgFontSize
	gap := right.BBox.X - left.BBox.Right()
	if left.Text == "" || len(right.Text) < 1 || len(right.Text) > 2 || !asciiDigits(left.Text+right.Text) ||
		float32(math.Min(float64(size), float64(otherSize))) < float32(math.Max(float64(size), float64(otherSize)))*0.85 ||
		!(gap > size*0.4 && gap < size*1.3) {
		return false
	}
	vertical := left.BBox.Union(right.BBox)
	band := NewRect(left.BBox.Right(), vertical.Y, gap, vertical.Height)
	for wordIndex, word := range words {
		if wordIndex != index && wordIndex != index+1 && band.IntersectionArea(word.BBox) > 0 {
			return false
		}
	}
	return true
}

func asciiDigits(text string) bool {
	if text == "" {
		return false
	}
	for index := 0; index < len(text); index++ {
		if text[index] < '0' || text[index] > '9' {
			return false
		}
	}
	return true
}

func textLinesToStyledLines(lines []TextLine) []StyledLine {
	styled := make([]StyledLine, 0, len(lines))
	var previousTop *float32
	quoteStack := make([]rune, 0)
	for _, line := range lines {
		runs := make([]StyledRun, 0)
		previousRight := float32(0)
		size := float32(1)
		pushRun := func(text string, box Rect, fontSize float32, bold, italic, wordBoundary bool) {
			text = strings.TrimSpace(text)
			if text == "" {
				return
			}
			if len(runs) > 0 {
				previous := runs[len(runs)-1]
				if shouldInsertWordSpace(previous.Text, text, box.X-previousRight, fontSize) || (wordBoundary && wordBoundaryRequiresSpace(previous.Text, text)) {
					runs = append(runs, StyledRun{Text: " ", Bold: previous.Bold && bold, Italic: previous.Italic && italic})
				}
			}
			runs = append(runs, StyledRun{Text: text, Bold: bold, Italic: italic})
			updateQuoteStack(text, &quoteStack)
			previousRight = box.Right()
			if fontSize > size {
				size = fontSize
			}
		}
		for _, word := range line.Words {
			if len(word.Chars) == 0 || charsText(word.Chars) != word.Text {
				pushRun(word.Text, word.BBox, word.AvgFontSize, word.IsBold, word.IsItalic, true)
				continue
			}
			for start := 0; start < len(word.Chars); {
				end := start + 1
				first := word.Chars[start]
				for end < len(word.Chars) {
					current := word.Chars[end]
					if current.Sequence != first.Sequence || current.FontWeight != first.FontWeight || current.IsItalic != first.IsItalic || math.Float32bits(current.FontSize) != math.Float32bits(first.FontSize) {
						break
					}
					end++
				}
				box := first.BBox
				var text strings.Builder
				for _, character := range word.Chars[start:end] {
					box = box.Union(character.BBox)
					text.WriteRune(character.Char)
				}
				pushRun(text.String(), box, first.FontSize, first.FontWeight == FontWeightBold, first.IsItalic, start == 0)
				start = end
			}
		}
		if len(runs) == 0 {
			continue
		}
		gapBefore := float32(0)
		if previousTop != nil {
			gapBefore = max(0, *previousTop-line.BBox.Y)
		}
		top := line.BBox.Y
		previousTop = &top
		right := line.BBox.X
		for _, word := range line.Words {
			if strings.TrimSpace(word.Text) != "" {
				right = max(right, word.BBox.Right())
			}
		}
		styled = append(styled, StyledLine{Runs: runs, Size: size, GapBefore: gapBefore, Left: line.BBox.X, Right: right, Y: line.BBox.Y})
	}
	return styled
}

func updateQuoteStack(text string, quoteStack *[]rune) bool {
	closedQuote := false
	for _, character := range text {
		stack := *quoteStack
		if len(stack) > 0 && stack[len(stack)-1] == character {
			*quoteStack = stack[:len(stack)-1]
			closedQuote = true
			continue
		}
		var close rune
		switch character {
		case '„':
			close = '“'
		case '«':
			close = '»'
		case '“':
			close = '”'
		case '‘':
			close = '’'
		}
		if close != 0 {
			*quoteStack = append(*quoteStack, close)
		}
	}
	return closedQuote
}

func shouldInsertWordSpace(previous, next string, gap, fontSize float32) bool {
	firstNext, ok := firstRune(next)
	previousLast, _ := lastRune(previous)
	if suppressWordBoundarySpace(previous, firstNext, previousLast, ok) {
		return false
	}
	if firstNext == '(' || firstNext == '«' || firstNext == '„' {
		return true
	}
	if crossesLatinCyrillicWordBoundary(previous, next) || crossesCyrillicDigitBoundary(previous, next) {
		return true
	}
	return gap > max(fontSize, 1)*0.18
}

func wordBoundaryRequiresSpace(previous, next string) bool {
	firstNext, hasNext := firstRune(next)
	previousLast, _ := lastRune(previous)
	return !suppressWordBoundarySpace(previous, firstNext, previousLast, hasNext) && !crossesLatinDigitBoundary(previous, next)
}

func suppressWordBoundarySpace(previous string, firstNext, previousLast rune, hasNext bool) bool {
	return !hasNext || strings.ContainsRune(",.;:!?»”’)]}", firstNext) || endsWithLineHyphen(previous) || strings.ContainsRune("«“‘([{", previousLast) || isLineHyphen(firstNext)
}

func crossesLatinCyrillicWordBoundary(previous, next string) bool {
	previousCharacter, previousOK := lastAlphanumeric(previous)
	nextCharacter, nextOK := firstAlphanumeric(next)
	if !previousOK || !nextOK {
		return false
	}
	return (isCyrillic(previousCharacter) && isLatin(nextCharacter)) || (isLatin(previousCharacter) && isCyrillic(nextCharacter))
}

func crossesCyrillicDigitBoundary(previous, next string) bool {
	previousCharacter, previousOK := lastAlphanumeric(previous)
	nextCharacter, nextOK := firstAlphanumeric(next)
	if !previousOK || !nextOK {
		return false
	}
	return (isCyrillic(previousCharacter) && unicode.IsNumber(nextCharacter)) || (unicode.IsNumber(previousCharacter) && isCyrillic(nextCharacter))
}

func crossesLatinDigitBoundary(previous, next string) bool {
	previousCharacter, previousOK := lastAlphanumeric(previous)
	nextCharacter, nextOK := firstAlphanumeric(next)
	if !previousOK || !nextOK {
		return false
	}
	return (isLatin(previousCharacter) && unicode.IsNumber(nextCharacter)) || (unicode.IsNumber(previousCharacter) && isLatin(nextCharacter))
}

func isLatin(character rune) bool {
	return (character >= 'A' && character <= 'Z') || (character >= 'a' && character <= 'z') || (character >= 0x00C0 && character <= 0x024F) || (character >= 0x1E00 && character <= 0x1EFF)
}

func isCyrillic(character rune) bool {
	return (character >= 0x0400 && character <= 0x052F) || (character >= 0x1C80 && character <= 0x1C8F) || (character >= 0x2DE0 && character <= 0x2DFF) || (character >= 0xA640 && character <= 0xA69F)
}

func stripPageLabelLines(lines *[]StyledLine, pageNumber int) {
	if lines == nil {
		return
	}
	expected := stringInt(pageNumber)
	kept := (*lines)[:0]
	for _, line := range *lines {
		if strings.TrimSpace(line.Text()) != expected {
			kept = append(kept, line)
		}
	}
	*lines = kept
}

func stripPageLabelsByContentPosition(pages [][]StyledLine) {
	for pageIndex := range pages {
		stripPageLabelLines(&pages[pageIndex], pageIndex+1)
	}
}

func stringInt(value int) string {
	return strconv.Itoa(value)
}

func appendRuns(target *[]StyledRun, runs []StyledRun) {
	for _, run := range runs {
		current := *target
		if len(current) > 0 && current[len(current)-1].Bold == run.Bold && current[len(current)-1].Italic == run.Italic {
			current[len(current)-1].Text += run.Text
		} else {
			*target = append(current, run)
		}
	}
}

func firstContentStyle(line StyledLine) (bool, bool, bool) {
	for _, run := range line.Runs {
		if strings.TrimSpace(run.Text) != "" {
			return run.Bold, run.Italic, true
		}
	}
	return false, false, false
}

func lastContentStyle(line StyledLine) (bool, bool, bool) {
	for index := len(line.Runs) - 1; index >= 0; index-- {
		run := line.Runs[index]
		if strings.TrimSpace(run.Text) != "" {
			return run.Bold, run.Italic, true
		}
	}
	return false, false, false
}

func bodyTextSize(pages [][]StyledLine) float32 {
	sizes := make([]float32, 0)
	for _, page := range pages {
		for _, line := range page {
			if strings.TrimSpace(line.Text()) != "" {
				sizes = append(sizes, line.Size)
			}
		}
	}
	sort.Slice(sizes, func(left, right int) bool { return sizes[left] < sizes[right] })
	type sizeCount struct {
		size  float32
		count int
	}
	counts := make([]sizeCount, 0)
	for _, size := range sizes {
		found := false
		for index := range counts {
			if float32(math.Abs(float64(size-counts[index].size))) < 0.5 {
				counts[index].count++
				found = true
				break
			}
		}
		if !found {
			counts = append(counts, sizeCount{size: size, count: 1})
		}
	}
	bestSize, bestCount := float32(12), 0
	for _, item := range counts {
		if item.count > bestCount || (item.count == bestCount && item.size < bestSize) {
			bestSize, bestCount = item.size, item.count
		}
	}
	return max(bestSize, 1)
}

func bodyRightEdge(pages [][]StyledLine, bodySize float32) (float32, bool) {
	rights := make([]float32, 0)
	for _, page := range pages {
		for _, line := range page {
			if strings.TrimSpace(line.Text()) == "" || float32(math.Abs(float64(line.Size-bodySize))) > bodySize*0.05 || line.Right-line.Left < 20*bodySize {
				continue
			}
			rights = append(rights, line.Right)
		}
	}
	if len(rights) < 8 {
		return 0, false
	}
	sort.Slice(rights, func(left, right int) bool { return rights[left] < rights[right] })
	index := int(math.Ceil(float64(len(rights))*0.9)) - 1
	return rights[index], true
}

func isHeadingCandidate(line StyledLine, bodySize float32) bool {
	text := line.Text()
	textLength := runeCount(text)
	if textLength > 160 {
		return false
	}
	contentCount, boldCount := 0, 0
	for _, run := range line.Runs {
		if strings.TrimSpace(run.Text) != "" {
			contentCount++
			if run.Bold {
				boldCount++
			}
		}
	}
	fullyBold := contentCount > 0 && contentCount == boldCount
	shortColonHeading := textLength <= 80 && strings.HasSuffix(strings.TrimRightFunc(text, unicode.IsSpace), ":")
	emphasizedHeading := line.Size >= bodySize*1.08 && (fullyBold || shortColonHeading)
	prominentAndIsolated := line.Size >= bodySize*1.35 && line.GapBefore >= bodySize*1.5 && textLength <= 80
	return emphasizedHeading || prominentAndIsolated
}

func lowercaseProseContinuationShape(previous, next StyledLine) bool {
	previousEnd := trimProseEnding(previous.Text())
	nextStart := strings.TrimLeftFunc(next.Text(), unicode.IsSpace)
	last, lastOK := lastRune(previousEnd)
	first, firstOK := firstRune(nextStart)
	if !lastOK || !firstOK || strings.ContainsRune(".!?…", last) || !unicode.IsLower(first) {
		return false
	}
	similarSize := float32(math.Abs(float64(previous.Size-next.Size))) <= max(previous.Size, next.Size)*0.05
	compatiblePosition := float32(math.Abs(float64(previous.Left-next.Left))) <= previous.Size*0.5
	return similarSize && compatiblePosition
}

func lowercaseProseContinuation(previous, next StyledLine) bool {
	previousBold, previousItalic, previousOK := lastContentStyle(previous)
	nextBold, nextItalic, nextOK := firstContentStyle(next)
	return previousOK && nextOK && previousBold == nextBold && previousItalic == nextItalic && lowercaseProseContinuationShape(previous, next)
}

func isOpeningTitleCandidate(line StyledLine, bodySize float32, index int) bool {
	text := line.Text()
	return index == 0 && (runeCount(text) <= 160 || (strings.HasPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), "[") && runeCount(text) <= 500)) && line.Size >= bodySize*1.35
}

func isOpeningQuote(character rune) bool {
	return strings.ContainsRune("«„“‘\"'", character)
}

func openingQuoteContinuesUnfinishedText(previousText, nextText string) bool {
	previousEnd := trimProseEnding(previousText)
	nextStart := strings.TrimLeftFunc(nextText, unicode.IsSpace)
	openingQuote, ok := firstRune(nextStart)
	if !ok || !isOpeningQuote(openingQuote) {
		return false
	}
	remainder := string([]rune(nextStart)[1:])
	quoted, ok := firstNonspaceRune(remainder)
	if !ok || !unicode.IsLower(quoted) {
		return false
	}
	last, ok := lastRune(previousEnd)
	return ok && !strings.ContainsRune(".!?…:;", last)
}

func openingQuoteUppercaseContinuesUnfinishedText(previousText, nextText string) bool {
	previousEnd := trimProseEnding(previousText)
	nextStart := strings.TrimLeftFunc(nextText, unicode.IsSpace)
	openingQuote, ok := firstRune(nextStart)
	if !ok || !isOpeningQuote(openingQuote) {
		return false
	}
	remainder := string([]rune(nextStart)[1:])
	quoted, ok := firstNonspaceRune(remainder)
	if !ok || !unicode.IsUpper(quoted) {
		return false
	}
	last, ok := lastRune(previousEnd)
	return ok && !strings.ContainsRune(".!?…:;", last)
}

func hasUnclosedParenthesis(text string) bool {
	depth := 0
	for _, character := range text {
		switch character {
		case '(':
			depth++
		case ')':
			depth = max(0, depth-1)
		}
	}
	return depth > 0
}

func hasUnclosedGuillemet(text string) bool {
	depth := 0
	for _, character := range text {
		switch character {
		case '«':
			depth++
		case '»':
			depth = max(0, depth-1)
		}
	}
	return depth > 0
}

func endsWithGenitiveModifier(text string) bool {
	words := strings.Fields(text)
	if len(words) == 0 {
		return false
	}
	lastWord := strings.ToLower(strings.TrimFunc(words[len(words)-1], func(character rune) bool { return !unicode.IsLetter(character) }))
	return strings.HasSuffix(lastWord, "ого") || strings.HasSuffix(lastWord, "его")
}

func endsWithHonorificModifierPhrase(text string) bool {
	words := strings.Fields(text)
	if len(words) < 3 {
		return false
	}
	modifier := strings.ToLower(strings.TrimFunc(words[len(words)-3], func(character rune) bool { return !unicode.IsLetter(character) }))
	honorific := strings.ToLower(strings.TrimFunc(words[len(words)-2], func(character rune) bool { return !unicode.IsLetter(character) }))
	name := strings.TrimFunc(words[len(words)-1], func(character rune) bool { return !unicode.IsLetter(character) })
	first, hasFirst := firstRune(name)
	name = strings.ToLower(name)
	return honorific == "ув" && (strings.HasSuffix(modifier, "ом") || strings.HasSuffix(modifier, "ем")) && hasFirst && unicode.IsUpper(first) && (strings.HasSuffix(name, "ом") || strings.HasSuffix(name, "ем"))
}

func isCapitalizedNamePart(token string) bool {
	token = strings.TrimFunc(token, func(character rune) bool {
		return !unicode.IsLetter(character) && character != '-' && character != '\'' && character != '’'
	})
	characters := []rune(token)
	if len(characters) == 0 || !unicode.IsUpper(characters[0]) {
		return false
	}
	hasLower := false
	for _, character := range characters[1:] {
		if unicode.IsLower(character) {
			hasLower = true
		}
		if !unicode.IsLetter(character) && character != '-' && character != '\'' && character != '’' {
			return false
		}
	}
	return hasLower
}

func capitalizedNamePartsAtEnd(text string) int {
	words := strings.Fields(text)
	count := 0
	for index := len(words) - 1; index >= 0 && isCapitalizedNamePart(words[index]); index-- {
		count++
	}
	return count
}

func capitalizedNamePartsAtStart(text string) int {
	count := 0
	for _, word := range strings.Fields(text) {
		if !isCapitalizedNamePart(word) {
			break
		}
		count++
	}
	return count
}

func properNameContinuesAcrossPage(previous, next string) bool {
	return capitalizedNamePartsAtEnd(previous) > 0 && capitalizedNamePartsAtStart(next) > 0
}

func pageBoundaryContinues(previous, next StyledLine, bodySize float32, bodyRight *float32) bool {
	return pageBoundaryContinuesWithPosition(previous, next, bodySize, bodyRight, true)
}

func pageBoundaryQuoteContinues(previous, next StyledLine, bodySize float32, bodyRight *float32) bool {
	return pageBoundaryContinuesWithPosition(previous, next, bodySize, bodyRight, false)
}

func pageBoundaryContinuesWithPosition(previous, next StyledLine, bodySize float32, bodyRight *float32, requireCompatiblePosition bool) bool {
	previousText, nextText := previous.Text(), next.Text()
	previousEnd := trimProseEnding(previousText)
	lastCharacter, ok := lastRune(previousEnd)
	if !ok {
		return false
	}
	abbreviationContinuation := abbreviationContinues(previousText, nextText)
	if strings.ContainsRune(".!?…:;", lastCharacter) && !abbreviationContinuation {
		return false
	}
	nextStart := strings.TrimLeftFunc(nextText, unicode.IsSpace)
	firstCharacter, ok := firstRune(nextStart)
	if !ok {
		return false
	}
	emDashContinuation := firstCharacter == '—'
	continuationCharacter := firstCharacter
	if firstCharacter == '(' {
		continuationCharacter, ok = firstNonspaceRune(strings.TrimLeftFunc(strings.TrimPrefix(nextStart, "("), unicode.IsSpace))
		if !ok {
			continuationCharacter = 0
		}
	}
	hyphenatedContinuation := hyphenatedLineContinuation(previousText, nextText)
	lowercaseContinuation := unicode.IsLower(continuationCharacter)
	lowercaseProse := lowercaseProseContinuation(previous, next)
	quotedContinuation := openingQuoteContinuesUnfinishedText(previousText, nextText)
	quotedUppercaseContinuation := openingQuoteUppercaseContinuesUnfinishedText(previousText, nextText)
	properNameContinuation := properNameContinuesAcrossPage(previousText, nextText)
	fullLineContinuation := false
	if bodyRight != nil {
		trimmed := strings.TrimRightFunc(previousText, func(character rune) bool {
			return unicode.IsSpace(character) || strings.ContainsRune("\"'»”’)]}", character)
		})
		last, hasLast := lastRune(trimmed)
		fullLineContinuation = *bodyRight > previous.Left && previous.Right-previous.Left >= 0.85*(*bodyRight-previous.Left) && hasLast && unicode.IsLetter(last)
	}
	previousLower := strings.ToLower(previousEnd)
	lastWord := ""
	if words := strings.Fields(previousEnd); len(words) > 0 {
		lastWord = strings.ToLower(words[len(words)-1])
	}
	uppercaseContinuation := unicode.IsUpper(continuationCharacter) && (hasUnclosedParenthesis(previousText) || hasUnclosedGuillemet(previousText) || strings.HasSuffix(previousLower, "группы") || strings.HasSuffix(previousLower, "бояться") || lastWord == "если" || endsWithGenitiveModifier(previousEnd) || endsWithHonorificModifierPhrase(previousEnd) || properNameContinuation || fullLineContinuation)
	if (!lowercaseContinuation && !uppercaseContinuation && !abbreviationContinuation && !emDashContinuation && !quotedContinuation && !quotedUppercaseContinuation && !hyphenatedContinuation) || isHeadingCandidate(previous, bodySize) || (isHeadingCandidate(next, bodySize) && !lowercaseProse && !quotedUppercaseContinuation) {
		return false
	}
	similarSize := float32(math.Abs(float64(previous.Size-next.Size))) <= max(previous.Size, next.Size)*0.05
	previousBold, previousItalic, previousHasStyle := lastContentStyle(previous)
	firstBold, firstItalic, firstHasStyle := firstContentStyle(next)
	matchingStyle := previousHasStyle && firstHasStyle && previousBold == firstBold && previousItalic == firstItalic
	if previousHasStyle && !matchingStyle {
		for _, run := range next.Runs {
			if strings.TrimSpace(run.Text) != "" && run.Bold == previousBold && run.Italic == previousItalic {
				matchingStyle = true
				break
			}
		}
	}
	compatiblePosition := float32(math.Abs(float64(previous.Left-next.Left))) <= previous.Size*0.5
	return similarSize && matchingStyle && (!requireCompatiblePosition || compatiblePosition)
}

func abbreviationContinues(previous, next string) bool {
	previous = strings.TrimRightFunc(previous, func(character rune) bool {
		return unicode.IsSpace(character) || strings.ContainsRune("\"'»”’)", character)
	})
	previous = strings.ToLower(strings.Join(strings.Fields(previous), " "))
	var abbreviation string
	for _, candidate := range proseAbbreviations {
		prefix, found := strings.CutSuffix(previous, candidate)
		if found && (prefix == "" || unicode.IsSpace(lastRuneMust(prefix))) {
			abbreviation = candidate
			break
		}
	}
	if abbreviation == "" {
		return false
	}
	first, ok := firstRune(strings.TrimLeftFunc(next, unicode.IsSpace))
	return ok && (unicode.IsLower(first) || (abbreviation == "ув." && unicode.IsUpper(first)))
}

func largeGapContinuesSentence(previous, next StyledLine) bool {
	if lowercaseProseContinuation(previous, next) {
		return true
	}
	previousText, nextText := previous.Text(), next.Text()
	previousEnd := strings.TrimRightFunc(previousText, unicode.IsSpace)
	last, hasLast := lastRune(previousEnd)
	first, hasFirst := firstRune(strings.TrimLeftFunc(nextText, unicode.IsSpace))
	if !hasFirst {
		return false
	}
	continuesAfterPunctuation := hasLast && strings.ContainsRune(",;:", last) && unicode.IsLower(first)
	continuesAfterAbbreviation := abbreviationContinues(previousText, nextText)
	continuesBeforeQuote := openingQuoteContinuesUnfinishedText(previousText, nextText)
	if !continuesAfterPunctuation && !continuesAfterAbbreviation && !continuesBeforeQuote {
		return false
	}
	similarSize := float32(math.Abs(float64(previous.Size-next.Size))) <= max(previous.Size, next.Size)*0.05
	previousBold, previousItalic, previousOK := lastContentStyle(previous)
	nextBold, nextItalic, nextOK := firstContentStyle(next)
	matchingStyle := previousOK && nextOK && previousBold == nextBold && previousItalic == nextItalic
	compatiblePosition := float32(math.Abs(float64(previous.Left-next.Left))) <= previous.Size*0.5
	return similarSize && matchingStyle && compatiblePosition
}

func largeGapStartsParagraph(previous, next StyledLine) bool {
	return next.GapBefore > max(next.Size, previous.Size)*1.8 && !largeGapContinuesSentence(previous, next)
}

func pagesToText(pages [][]StyledLine) string {
	bodySize := bodyTextSize(pages)
	bodyRightValue, hasBodyRight := bodyRightEdge(pages, bodySize)
	var bodyRight *float32
	if hasBodyRight {
		bodyRight = &bodyRightValue
	}
	var text strings.Builder
	var previousPageLast *StyledLine
	for _, page := range pages {
		lines := make([]StyledLine, 0, len(page))
		for _, line := range page {
			if strings.TrimSpace(line.Text()) != "" {
				lines = append(lines, line)
			}
		}
		if len(lines) == 0 {
			previousPageLast = nil
			continue
		}
		first := lines[0]
		if previousPageLast != nil && text.Len() > 0 {
			if hyphenatedLineContinuation(previousPageLast.Text(), first.Text()) {
				if discretionaryLineHyphen(previousPageLast.Text(), first.Text()) {
					removeLineEndingHyphen(&text)
				}
			} else if pageBoundaryContinues(*previousPageLast, first, bodySize, bodyRight) {
				text.WriteByte('\n')
			} else {
				text.WriteString("\n\n")
			}
		}
		if text.Len() > 0 && previousPageLast == nil {
			text.WriteString("\n\n")
		}
		for index, line := range lines {
			if index > 0 {
				previous := lines[index-1]
				if hyphenatedLineContinuation(previous.Text(), line.Text()) {
					if discretionaryLineHyphen(previous.Text(), line.Text()) {
						removeLineEndingHyphen(&text)
					}
				} else if lowercaseProseContinuation(previous, line) {
					text.WriteByte(' ')
				} else if largeGapStartsParagraph(previous, line) {
					text.WriteString("\n\n")
				} else {
					text.WriteByte('\n')
				}
			}
			text.WriteString(line.Text())
		}
		last := lines[len(lines)-1]
		previousPageLast = &last
	}
	return text.String()
}

func removeLineEndingHyphen(text *strings.Builder) {
	value := strings.TrimRightFunc(text.String(), unicode.IsSpace)
	if last, ok := lastRune(value); ok && isLineHyphen(last) {
		value = string([]rune(value)[:runeCount(value)-1])
	}
	text.Reset()
	text.WriteString(value)
}

func mergeWrappedTitleLines(pages [][]StyledLine) {
	allLines := make([]StyledLine, 0)
	for _, page := range pages {
		for _, line := range page {
			if strings.TrimSpace(line.Text()) != "" {
				allLines = append(allLines, line)
			}
		}
	}
	if len(allLines) == 0 {
		return
	}
	sizes := make([]float32, len(allLines))
	for index, line := range allLines {
		sizes[index] = line.Size
	}
	sort.Slice(sizes, func(left, right int) bool { return sizes[left] < sizes[right] })
	bodySize := sizes[0]
	for _, size := range sizes {
		if size < bodySize {
			bodySize = size
		}
	}
	bodySize = max(bodySize, 1)
	for pageIndex := range pages {
		page := pages[pageIndex]
		lineIndex := 0
		for lineIndex+1 < len(page) {
			previous, next := page[lineIndex], page[lineIndex+1]
			titleContinuation := strings.HasPrefix(strings.TrimLeftFunc(previous.Text(), unicode.IsSpace), "[")
			openingTitleContinuation := lineIndex == 0 && isOpeningTitleCandidate(previous, bodySize, lineIndex)
			isHeadingSized := func(line StyledLine) bool {
				return (runeCount(line.Text()) <= 160 || (titleContinuation && runeCount(line.Text()) <= 500)) && line.Size >= bodySize*1.08
			}
			similarSize := float32(math.Abs(float64(previous.Size-next.Size))) <= max(previous.Size, next.Size)*0.05
			tightLeading := next.GapBefore <= previous.Size*1.55
			previousBold, previousItalic, previousOK := lastContentStyle(previous)
			nextBold, nextItalic, nextOK := firstContentStyle(next)
			matchingStyle := previousOK && nextOK && previousBold == nextBold && previousItalic == nextItalic
			if !(isHeadingSized(previous) && isHeadingSized(next) && similarSize && tightLeading && (matchingStyle || titleContinuation || openingTitleContinuation)) {
				lineIndex++
				continue
			}
			pushLineSeparator(&page[lineIndex].Runs, next.Runs)
			appendRuns(&page[lineIndex].Runs, next.Runs)
			page[lineIndex].Size = max(page[lineIndex].Size, next.Size)
			page[lineIndex].Right = max(page[lineIndex].Right, next.Right)
			page[lineIndex].QuoteMember = page[lineIndex].QuoteMember || next.QuoteMember
			pages[pageIndex] = append(page[:lineIndex+1], page[lineIndex+2:]...)
			page = pages[pageIndex]
		}
	}
}

type quoteSpanEventKind uint8

const (
	quoteLineEvent quoteSpanEventKind = iota
	quoteImageEvent
)

type quoteSpanEvent struct {
	kind  quoteSpanEventKind
	page  int
	index int
}

func expandQuoteSpans(pages [][]StyledLine, pageImages [][]PositionedImage) {
	events := make([]quoteSpanEvent, 0)
	for pageIndex, page := range pages {
		var images []int
		if pageIndex < len(pageImages) {
			images = make([]int, len(pageImages[pageIndex]))
			for index := range images {
				images[index] = index
			}
			sort.SliceStable(images, func(left, right int) bool {
				leftImage, rightImage := pageImages[pageIndex][images[left]], pageImages[pageIndex][images[right]]
				switch {
				case leftImage.Y != nil && rightImage.Y != nil:
					return *leftImage.Y > *rightImage.Y
				case leftImage.Y != nil:
					return true
				case rightImage.Y != nil:
					return false
				default:
					return false
				}
			})
		}
		nextImage := 0
		for lineIndex, line := range page {
			if strings.TrimSpace(line.Text()) == "" {
				continue
			}
			for nextImage < len(images) {
				imageY := pageImages[pageIndex][images[nextImage]].Y
				if imageY == nil || *imageY < line.Y {
					break
				}
				events = append(events, quoteSpanEvent{kind: quoteImageEvent, page: pageIndex, index: images[nextImage]})
				nextImage++
			}
			events = append(events, quoteSpanEvent{kind: quoteLineEvent, page: pageIndex, index: lineIndex})
		}
		for nextImage < len(images) {
			events = append(events, quoteSpanEvent{kind: quoteImageEvent, page: pageIndex, index: images[nextImage]})
			nextImage++
		}
	}
	markerEvents := make([]int, 0)
	for eventIndex, event := range events {
		if event.kind == quoteLineEvent && pages[event.page][event.index].QuoteMember {
			markerEvents = append(markerEvents, eventIndex)
		}
	}
	if len(markerEvents) == 0 {
		return
	}
	type span struct{ start, end int }
	spans := make([]span, 0)
	spanStart, previousMarker := markerEvents[0], markerEvents[0]
	for _, marker := range markerEvents[1:] {
		interveningText, hasImage := 0, false
		for _, event := range events[previousMarker+1 : marker] {
			if event.kind == quoteImageEvent {
				hasImage = true
			} else if !pages[event.page][event.index].QuoteMember {
				interveningText++
			}
		}
		if interveningText > 1 || (interveningText == 1 && !hasImage) {
			spans = append(spans, span{start: spanStart, end: previousMarker})
			spanStart = marker
		}
		previousMarker = marker
	}
	spans = append(spans, span{start: spanStart, end: previousMarker})
	for _, item := range spans {
		for _, event := range events[item.start : item.end+1] {
			if event.kind == quoteLineEvent {
				pages[event.page][event.index].QuoteMember = true
			} else if event.page < len(pageImages) && event.index < len(pageImages[event.page]) {
				pageImages[event.page][event.index].QuoteMember = true
			}
		}
	}
}

func trimProseEnding(text string) string {
	return strings.TrimRightFunc(text, func(character rune) bool {
		return unicode.IsSpace(character) || strings.ContainsRune("\"'»”’)", character)
	})
}

func firstRuneIsAlphanumeric(text string) bool {
	character, ok := firstRune(text)
	return ok && isAlphanumeric(character)
}

func isAlphanumeric(character rune) bool {
	return unicode.IsLetter(character) || unicode.IsNumber(character)
}

func firstAlphanumeric(text string) (rune, bool) {
	for _, character := range text {
		if isAlphanumeric(character) {
			return character, true
		}
	}
	return 0, false
}

func lastAlphanumeric(text string) (rune, bool) {
	runes := []rune(strings.TrimRightFunc(text, unicode.IsSpace))
	for index := len(runes) - 1; index >= 0; index-- {
		if isAlphanumeric(runes[index]) {
			return runes[index], true
		}
	}
	return 0, false
}

func firstNonspaceRune(text string) (rune, bool) {
	return firstRune(strings.TrimLeftFunc(text, unicode.IsSpace))
}

func lastRune(text string) (rune, bool) {
	runes := []rune(text)
	if len(runes) == 0 {
		return 0, false
	}
	return runes[len(runes)-1], true
}

func lastRuneMust(text string) rune {
	character, _ := lastRune(text)
	return character
}

func runeCount(text string) int { return len([]rune(text)) }

func endsWithLineHyphen(text string) bool {
	character, ok := lastRune(text)
	return ok && isLineHyphen(character)
}
