package pdf

import (
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	trailingDisclaimerSearchPages = 3
	investmentDisclaimerEnd       = "данный документ не является личной инвестиционной рекомендацией"
)

func filenameDisplayTitle(filename string) string {
	basename := filename
	if index := strings.LastIndexAny(basename, "/\\"); index >= 0 {
		basename = basename[index+1:]
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(basename, ".pdf"), ".PDF")
	return trimSkladchikProviderSuffix(stem)
}

func trimSkladchikProviderSuffix(stem string) string {
	const suffix = "[skladchik.org]"
	if len(stem) >= len(suffix) && strings.EqualFold(stem[len(stem)-len(suffix):], suffix) {
		return strings.TrimRight(stem[:len(stem)-len(suffix)], " \t")
	}
	return stem
}

// FilenameDisplayTitle returns the publication title derived from a source
// filename, excluding provider suffixes and export-only metadata.
func FilenameDisplayTitle(filename string) string {
	return filenameDisplayTitle(filename)
}

func hasPublicationDate(text string) bool {
	parts := strings.Fields(text)
	if len(parts) != 3 || !hasPublicationDayAndMonth(parts[:2]) {
		return false
	}
	year := parts[2]
	return len(year) == 4 && asciiDigits(year)
}

func hasPublicationDayAndMonth(parts []string) bool {
	if len(parts) != 2 {
		return false
	}
	dayText := strings.TrimFunc(parts[0], func(character rune) bool { return !unicode.IsDigit(character) })
	day, err := strconv.Atoi(dayText)
	month := strings.TrimFunc(parts[1], func(character rune) bool { return !unicode.IsLetter(character) })
	return err == nil && day >= 1 && day <= 31 && isRussianMonth(month)
}

func isRussianMonth(month string) bool {
	month = strings.ToLower(month)
	for _, prefix := range []string{"янв", "фев", "мар", "апр", "май", "июн", "июл", "авг", "сен", "окт", "ноя", "дек"} {
		if strings.HasPrefix(month, prefix) {
			return true
		}
	}
	return false
}

func isReadingDuration(text string) bool {
	parts := strings.Fields(text)
	if len(parts) != 2 || !asciiDigits(parts[0]) {
		return false
	}
	unit := strings.TrimFunc(parts[1], func(character rune) bool { return !unicode.IsLetter(character) })
	switch unit {
	case "минута", "минуты", "минут", "минуту", "час", "часа", "часов":
		return true
	default:
		return false
	}
}

func hasPublicationDateAndDuration(text string) bool {
	parts := strings.Fields(text)
	return len(parts) == 5 && hasPublicationDate(strings.Join(parts[:3], " ")) && isReadingDuration(strings.Join(parts[3:], " "))
}

func hasPublicationTimestamp(text string) bool {
	lower := strings.ToLower(text)
	hasMonth := false
	for _, month := range []string{"янв", "фев", "мар", "апр", "май", "июн", "июл", "авг", "сен", "окт", "ноя", "дек"} {
		hasMonth = hasMonth || strings.Contains(lower, month)
	}
	if !hasMonth {
		return false
	}
	for _, part := range strings.Fields(text) {
		pieces := strings.Split(part, ":")
		if len(pieces) == 2 && len(pieces[0]) >= 1 && len(pieces[0]) <= 2 && len(pieces[1]) == 2 && asciiDigits(pieces[0]) && asciiDigits(pieces[1]) {
			return true
		}
	}
	return false
}

func sponsrTimestampPrefixLength(parts []string) int {
	if len(parts) >= 3 && hasPublicationDayAndMonth(parts[:2]) && isPublicationClock(parts[2]) {
		return 3
	}
	if len(parts) >= 4 && hasPublicationDate(strings.Join(parts[:3], " ")) && isPublicationClock(parts[3]) {
		return 4
	}
	return 0
}

func isPublicationClock(text string) bool {
	parts := strings.Split(text, ":")
	return len(parts) == 2 && len(parts[0]) >= 1 && len(parts[0]) <= 2 && len(parts[1]) == 2 && asciiDigits(parts[0]) && asciiDigits(parts[1])
}

func isSponsrPublicationTimestampMetadata(text string) bool {
	parts := strings.Fields(text)
	timestampLength := sponsrTimestampPrefixLength(parts)
	if timestampLength == 0 {
		return false
	}
	if len(parts) == timestampLength {
		return true
	}
	return len(parts) == timestampLength+2 && isReadingDuration(strings.Join(parts[timestampLength:], " "))
}

func removePublicationTimestamp(text string) string {
	lineEnd := strings.IndexByte(text, '\n')
	if lineEnd < 0 {
		parts := strings.Fields(text)
		timestampLength := sponsrTimestampPrefixLength(parts)
		if timestampLength > 0 && len(parts) >= timestampLength+2 && isReadingDuration(strings.Join(parts[timestampLength:timestampLength+2], " ")) {
			end := endOfFields(text, timestampLength+2)
			return strings.TrimLeftFunc(text[end:], func(character rune) bool { return unicode.IsSpace(character) || character == '\uFFFD' })
		}
		if isSponsrPublicationTimestampMetadata(strings.TrimSpace(text)) {
			return ""
		}
		return text
	}
	firstLine, rest := text[:lineEnd], text[lineEnd+1:]
	if isSponsrPublicationTimestampMetadata(strings.TrimSpace(firstLine)) {
		return strings.TrimLeftFunc(rest, unicode.IsSpace)
	}
	return text
}

func endOfFields(text string, fieldCount int) int {
	end := 0
	for index := 0; index < fieldCount; index++ {
		remaining := text[end:]
		trimmed := strings.TrimLeftFunc(remaining, unicode.IsSpace)
		end += len(remaining) - len(trimmed)
		if nextSpace := strings.IndexFunc(trimmed, unicode.IsSpace); nextSpace >= 0 {
			end += nextSpace
		} else {
			end += len(trimmed)
			break
		}
	}
	return end
}

func classifyPromotion(filename, firstPage string) string {
	name := strings.ReplaceAll(strings.ToLower(filename), "ё", "е")
	page := strings.ReplaceAll(strings.ToLower(firstPage), "ё", "е")
	for _, signal := range []string{"если вы еще не в клубе", "рекламный материал", "join the club", "subscribe now"} {
		if strings.Contains(name, signal) || strings.Contains(page, signal) {
			return "promotional"
		}
	}
	if hasLeadingAdvertisementLabel(firstPage) {
		return "promotional"
	}
	return "publish"
}

func hasLeadingAdvertisementLabel(firstPage string) bool {
	firstParagraph := strings.TrimSpace(strings.SplitN(firstPage, "\n", 2)[0])
	firstParagraph = strings.TrimLeft(firstParagraph, " \t\"'«([—–-•")
	firstParagraph = strings.ToLower(strings.ReplaceAll(firstParagraph, "ё", "е"))
	return firstParagraph == "реклама" || strings.HasPrefix(firstParagraph, "реклама:") || strings.HasPrefix(firstParagraph, "реклама.")
}

func normalizedPromotionText(text string) string {
	text = strings.ToLower(strings.ReplaceAll(text, "ё", "е"))
	var normalized strings.Builder
	for _, character := range text {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			normalized.WriteRune(character)
		} else {
			normalized.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(normalized.String()), " ")
}

func isSkladchikPromotion(text string) bool {
	normalized := normalizedPromotionText(text)
	return strings.Contains(normalized, "skladchik org") && strings.Contains(normalized, "ты еще не в клубе") && strings.Contains(normalized, "что такое клуб складчик")
}

func isSkladchikPurchasePromotion(text string) bool {
	normalized := normalizedPromotionText(text)
	return strings.HasPrefix(normalized, "куплено на") && strings.Contains(normalized, "skladchik org")
}

const maxSkladchikInlineAdLines = 6

func stripLeadingSkladchikPurchasePreamble(page *[]StyledLine) {
	if page == nil || len(*page) == 0 {
		return
	}
	lines := *page
	parts := make([]string, 0, maxSkladchikInlineAdLines)
	lastLineIndex := -1
	matched := false
	for index, line := range lines {
		text := strings.TrimSpace(line.Text())
		if text == "" {
			continue
		}
		normalized := normalizedPromotionText(text)
		if len(parts) == 0 && !strings.HasPrefix(normalized, "этот курс приобретен") {
			return
		}
		parts = append(parts, normalized)
		lastLineIndex = index
		joined := strings.Join(parts, " ")
		if strings.Contains(joined, "раньше всех") {
			matched = strings.Contains(joined, "честной совместной покупкой") &&
				(strings.Contains(joined, "skladchik org") || strings.Contains(joined, "складчик org")) &&
				strings.Contains(joined, "sklad ch")
			break
		}
		if len(parts) == maxSkladchikInlineAdLines {
			break
		}
	}
	if !matched {
		return
	}
	removeThrough := lastLineIndex
	for index := lastLineIndex + 1; index < len(lines); index++ {
		text := strings.TrimSpace(lines[index].Text())
		if text == "" {
			continue
		}
		if hasLeadingSkladchikInlineTimestamp(text) {
			removeThrough = index
		}
		break
	}
	kept := lines[removeThrough+1:]
	for _, line := range kept {
		if strings.TrimSpace(line.Text()) != "" {
			*page = kept
			return
		}
	}
}

func hasLeadingSkladchikInlineTimestamp(text string) bool {
	trimmed := strings.TrimSpace(text)
	return len(strings.Fields(trimmed)) == 3 && runeCount(trimmed) <= 20 && hasPublicationTimestamp(trimmed)
}

func isSkladchikBoundaryAd(lines []StyledLine) bool {
	text := make([]string, len(lines))
	for index := range lines {
		text[index] = lines[index].Text()
	}
	joined := strings.Join(text, "\n")
	return isSkladchikPromotion(joined) || isSkladchikPurchasePromotion(joined)
}

func removeSkladchikAdPages(pages *[][]StyledLine, pageImages *[][]PositionedImage) {
	for index := 0; index < len(*pages); {
		if isSkladchikBoundaryAd((*pages)[index]) {
			*pages = append((*pages)[:index], (*pages)[index+1:]...)
			if index < len(*pageImages) {
				*pageImages = append((*pageImages)[:index], (*pageImages)[index+1:]...)
			}
		} else {
			index++
		}
	}
}

func stripSponsrBranding(pages [][]StyledLine) {
	for pageIndex := range pages {
		kept := pages[pageIndex][:0]
		for _, line := range pages[pageIndex] {
			if !isSponsrBrandingLine(line.Text()) {
				kept = append(kept, line)
			}
		}
		pages[pageIndex] = kept
	}
}

func isSponsrBrandingLine(text string) bool {
	normalized := strings.ToLower(strings.TrimSpace(text))
	normalized = strings.NewReplacer("–", "-", "—", "-", "−", "-").Replace(normalized)
	normalized = strings.Join(strings.Fields(normalized), " ")
	return normalized == "кримсон аналитика - crimsonanalytics"
}

func stripSponsrPreamble(page *[]StyledLine) {
	lines := *page
	masthead := -1
	for index := 0; index < len(lines) && index < 6; index++ {
		if strings.ReplaceAll(strings.ToLower(strings.TrimSpace(lines[index].Text())), "ё", "е") == "sponsr" {
			masthead = index
			break
		}
	}
	if masthead < 0 {
		return
	}
	bodySize := float32(0)
	for _, line := range lines {
		if runeCount(line.Text()) >= 40 && (bodySize == 0 || line.Size < bodySize) {
			bodySize = line.Size
		}
	}
	if bodySize == 0 {
		for _, line := range lines {
			if bodySize == 0 || line.Size < bodySize {
				bodySize = line.Size
			}
		}
	}
	if bodySize == 0 {
		bodySize = 12
	}
	titleIndex := -1
	for index := masthead + 1; index < len(lines); index++ {
		text := lines[index].Text()
		if runeCount(text) >= 24 && (lines[index].Size >= bodySize*1.45 || strings.HasPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), "[")) {
			titleIndex = index
			break
		}
	}
	if titleIndex > 0 {
		*page = append([]StyledLine(nil), lines[titleIndex:]...)
	}
}

func stripCrimsonAnalyticsPreamble(page *[]StyledLine) {
	lines := *page
	brandingEnd := -1
	for start := 0; start < len(lines) && start < 8 && brandingEnd < 0; start++ {
		for width := 1; width <= 3; width++ {
			end := min(start+width, len(lines))
			parts := make([]string, 0, end-start)
			for _, line := range lines[start:end] {
				parts = append(parts, line.Text())
			}
			text := strings.ToLower(strings.Join(parts, " "))
			text = strings.NewReplacer("–", "-", "—", "-", "−", "-").Replace(text)
			if strings.Contains(text, "кримсон аналитика") && strings.Contains(text, "crimsonanalytics") {
				brandingEnd = end
				break
			}
		}
	}
	if brandingEnd < 0 {
		return
	}
	titleIndex := -1
	for index := brandingEnd; index < len(lines); index++ {
		text := lines[index].Text()
		if strings.HasPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), "[") && runeCount(text) >= 24 {
			titleIndex = index
			break
		}
	}
	if titleIndex < 0 {
		return
	}
	metadata := make([]string, 0, titleIndex-brandingEnd)
	for _, line := range lines[brandingEnd:titleIndex] {
		metadata = append(metadata, line.Text())
	}
	text := strings.Join(metadata, " ")
	lower := strings.ToLower(text)
	hasDuration := false
	for _, part := range strings.Fields(lower) {
		if asciiDigits(part) {
			hasDuration = true
		}
	}
	unitPresent := false
	for _, unit := range []string{"минута", "минуты", "минут", "час", "часа", "часов"} {
		unitPresent = unitPresent || strings.Contains(lower, unit)
	}
	if hasPublicationTimestamp(text) && hasDuration && unitPresent {
		*page = append([]StyledLine(nil), lines[titleIndex:]...)
	}
}

func isSNMIFilename(filename string) bool {
	base := filename
	if index := strings.LastIndexAny(base, "/\\"); index >= 0 {
		base = base[index+1:]
	}
	date, ok := strings.CutSuffix(base, " [skladchik.org].pdf")
	if !ok || len(date) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", date)
	return err == nil
}

func removeSNMIPublicationTimestamp(filename string, extracted *ExtractedText) {
	if extracted == nil || !isSNMIFilename(filename) {
		return
	}
	extracted.FullText = removeLeadingTimestamp(extracted.FullText)
	extracted.FirstPage = removeLeadingTimestamp(extracted.FirstPage)
	lines := strings.Split(extracted.HTML, "\n")
	for index, line := range lines {
		text := strings.TrimSpace(stripHTMLTags(line))
		if text == "" {
			continue
		}
		if isPublicationTimestamp(text) {
			lines = append(lines[:index], lines[index+1:]...)
			extracted.HTML = strings.TrimLeft(strings.Join(lines, "\n"), "\r\n")
		}
		break
	}
	extracted.Markdown = removeLeadingTimestamp(HTMLToMarkdown(extracted.HTML))
}

func removeLeadingTimestamp(text string) string {
	trimmed := strings.TrimLeftFunc(text, unicode.IsSpace)
	if len(trimmed) < 16 || !isPublicationTimestamp(trimmed[:16]) {
		return text
	}
	if len(trimmed) > 16 {
		r, _ := firstRune(trimmed[16:])
		if !unicode.IsSpace(r) {
			return text
		}
	}
	return strings.TrimLeftFunc(trimmed[16:], unicode.IsSpace)
}

func isPublicationTimestamp(text string) bool {
	if len(text) != 16 {
		return false
	}
	_, err := time.Parse("02.01.2006 15:04", text)
	return err == nil
}

func repairSponsrTitleFromFilename(filename string, extracted *ExtractedText) {
	title, ok := sponsrTitleFromFilename(filename)
	if !ok || extracted == nil {
		return
	}
	blocks := sponsrBodyBlocks(extracted.HTML, title)
	if len(blocks) > 0 {
		candidate := normalizeTitleForComparison(stripHTMLTags(blocks[0]))
		if isExpandedArticleTitle(title, candidate) {
			title = candidate
			markup := stripOuterArticleBlock(blocks[0])
			blocks = blocks[1:]
			returnedHTML := renderSponsrBody("<h2>"+markup+"</h2>", blocks)
			extracted.HTML = returnedHTML
			extracted.Markdown = HTMLToMarkdown(returnedHTML)
			extracted.FirstPage = rebaseTextOnArticleTitle(extracted.FirstPage, title, "\n")
			extracted.FullText = rebaseTextOnArticleTitle(extracted.FullText, title, "\n\n")
			return
		}
	}
	heading := "<h2><strong>" + escapeHTML(title) + "</strong></h2>"
	extracted.HTML = renderSponsrBody(heading, blocks)
	extracted.Markdown = HTMLToMarkdown(extracted.HTML)
	extracted.FirstPage = rebaseTextOnArticleTitle(extracted.FirstPage, title, "\n")
	extracted.FullText = rebaseTextOnArticleTitle(extracted.FullText, title, "\n\n")
}

func sponsrTitleFromFilename(filename string) (string, bool) {
	stem, ok := strings.CutSuffix(filename, ".pdf")
	if !ok {
		stem, ok = strings.CutSuffix(filename, ".PDF")
	}
	if !ok {
		return "", false
	}
	stem = strings.TrimSuffix(trimSkladchikProviderSuffix(stem), " [sklad")
	if index := strings.IndexByte(stem, '['); index >= 0 {
		stem = stem[index:]
	}
	title := normalizeTitleForComparison(strings.ReplaceAll(stem, "FAQ_", "FAQ:"))
	if strings.EqualFold(strings.TrimSpace(title), "[skladchik.org]") {
		return "", false
	}
	return title, strings.HasPrefix(title, "[")
}

func sponsrBodyBlocks(html, title string) []string {
	blocks := strings.Split(html, "\n")
	for len(blocks) > 0 && isSponsrPublicationMetadata(blocks[0]) {
		blocks = blocks[1:]
	}
	if len(blocks) > 0 {
		recovered := stripHTMLTags(blocks[0])
		if strings.HasPrefix(strings.TrimLeftFunc(recovered, unicode.IsSpace), "[Философское]") || normalizeTitleForComparison(recovered) == normalizeTitleForComparison(title) {
			blocks = blocks[1:]
		}
	}
	for len(blocks) > 0 && isSponsrPublicationMetadata(blocks[0]) {
		blocks = blocks[1:]
	}
	return blocks
}

func renderSponsrBody(heading string, blocks []string) string {
	parts := []string{heading}
	insideQuote := false
	for _, block := range blocks {
		insideQuote = insideQuote || strings.Contains(block, "<blockquote>")
		text := stripHTMLTags(block)
		rendered := block
		if insideQuote {
			rendered = strings.NewReplacer("<h1>", "<p>", "</h1>", "</p>", "<h2>", "<p>", "</h2>", "</p>", "<h3>", "<p>", "</h3>", "</p>").Replace(block)
		} else if !isBoldSponsrSection(block, text) {
			rendered = sponsrHeadingAsParagraph(block)
		}
		parts = append(parts, rendered)
		if strings.Contains(rendered, "</blockquote>") {
			insideQuote = false
		}
	}
	return strings.Join(parts, "\n")
}

func isBoldSponsrSection(block, text string) bool {
	return (strings.HasPrefix(block, "<h2>") || strings.HasPrefix(block, "<h3>")) && strings.Contains(block, "<strong>") && strings.TrimSpace(text) != "это не инвестиционные рекомендации" && runeCount(text) <= 100
}

func sponsrHeadingAsParagraph(block string) string {
	for _, tag := range []string{"h1", "h2", "h3"} {
		if body, ok := strings.CutPrefix(block, "<"+tag+">"); ok {
			if body, ok = strings.CutSuffix(body, "</"+tag+">"); ok {
				return "<p>" + body + "</p>"
			}
		}
	}
	return block
}

func isSponsrPublicationMetadata(block string) bool {
	text := strings.ReplaceAll(strings.ToLower(stripHTMLTags(block)), "ё", "е")
	// Article prose can mention a month and a time. Treat only short lines as
	// publication metadata so a normalized paragraph cannot be discarded just
	// because it contains an ordinary date or time later in the text.
	if len(strings.Fields(text)) > 8 {
		return false
	}
	return text == "sponsr" || strings.Contains(text, "crimsonalter") || isSponsrPublicationTimestampMetadata(text) || hasPublicationDate(text) || isReadingDuration(text) || hasPublicationDateAndDuration(text)
}

func isExpandedArticleTitle(preview, candidate string) bool {
	suffix, ok := strings.CutPrefix(candidate, preview)
	if !ok || suffix == "" {
		return false
	}
	first, _ := firstRune(suffix)
	return unicode.IsSpace(first) || strings.ContainsRune(":,;.!?—–-«(", first)
}

func stripOuterArticleBlock(block string) string {
	for _, tag := range []string{"p", "h1", "h2", "h3", "h4", "h5", "h6"} {
		if content, ok := strings.CutPrefix(block, "<"+tag+">"); ok {
			if content, ok = strings.CutSuffix(content, "</"+tag+">"); ok {
				return content
			}
		}
	}
	return block
}

func rebaseTextOnArticleTitle(text, title, separator string) string {
	remaining := ""
	if index := strings.Index(text, title); index >= 0 {
		remaining = text[index+len(title):]
	} else {
		remaining = removePublicationTimestamp(text)
	}
	remaining = removeLeadingSponsrMetadataFromText(remaining)
	if remaining == "" {
		return title
	}
	return title + separator + remaining
}

func removeLeadingSponsrMetadataFromText(text string) string {
	remaining := strings.TrimLeftFunc(text, unicode.IsSpace)
	for {
		if remaining == "" {
			return ""
		}
		if lineEnd := strings.IndexByte(remaining, '\n'); lineEnd >= 0 {
			firstLine := strings.TrimSpace(remaining[:lineEnd])
			if firstLine == "" || isSponsrPublicationMetadata(firstLine) {
				remaining = strings.TrimLeftFunc(remaining[lineEnd+1:], unicode.IsSpace)
				continue
			}
			return remaining
		}
		if cleaned, ok := removeCombinedDateDurationPrefix(remaining); ok {
			remaining = strings.TrimLeftFunc(cleaned, unicode.IsSpace)
			continue
		}
		if isSponsrPublicationMetadata(remaining) {
			return ""
		}
		return remaining
	}
}

func removeCombinedDateDurationPrefix(text string) (string, bool) {
	parts := strings.Fields(text)
	if len(parts) < 5 || !hasPublicationDate(strings.Join(parts[:3], " ")) || !isReadingDuration(strings.Join(parts[3:5], " ")) {
		return "", false
	}
	last := parts[4]
	index := strings.Index(text, last)
	if index < 0 {
		return "", false
	}
	return text[index+len(last):], true
}

func stripTrailingSponsrNavigation(pages *[][]StyledLine, pageImages *[][]PositionedImage) {
	trailingStart := max(len(*pages)-trailingDisclaimerSearchPages, 0)
	marker := normalizedPromotionText("Пропуск на новостной деск")
	markerPage, markerLine := -1, -1
	for pageIndex := trailingStart; pageIndex < len(*pages); pageIndex++ {
		for lineIndex, line := range (*pages)[pageIndex] {
			if normalizedPromotionText(line.Text()) == marker {
				markerPage, markerLine = pageIndex, lineIndex
			}
		}
	}
	if markerPage >= 0 {
		teaserCount, hasDate, onlyNavigation := 0, false, true
		articleBodySize := bodyTextSize((*pages)[:markerPage])
		for pageIndex := markerPage; pageIndex < len(*pages); pageIndex++ {
			start := 0
			if pageIndex == markerPage {
				start = markerLine + 1
			}
			for _, line := range (*pages)[pageIndex][start:] {
				text := line.Text()
				if strings.TrimSpace(text) == "" {
					continue
				}
				if strings.HasPrefix(strings.TrimSpace(text), "[") {
					teaserCount += strings.Count(text, "[")
				}
				hasDate = hasDate || isNewsdeskPublicationDate(text)
				onlyNavigation = onlyNavigation && (isNewsdeskEndmatterLine(line, articleBodySize) || (teaserCount >= 2 && isWrappedNewsdeskTeaserLine(line, articleBodySize)))
			}
		}
		if onlyNavigation && teaserCount >= 2 && hasDate {
			markerY := (*pages)[markerPage][markerLine].Y
			(*pages)[markerPage] = (*pages)[markerPage][:markerLine]
			*pages = (*pages)[:markerPage+1]
			if markerPage < len(*pageImages) {
				images := (*pageImages)[markerPage][:0]
				for _, image := range (*pageImages)[markerPage] {
					if image.Y != nil && *image.Y >= markerY {
						images = append(images, image)
					}
				}
				(*pageImages)[markerPage] = images
			}
			if markerPage+1 < len(*pageImages) {
				*pageImages = (*pageImages)[:markerPage+1]
			}
			return
		}
	}
	type tokenPosition struct {
		token      string
		page, line int
	}
	tokens := make([]tokenPosition, 0)
	for pageIndex := trailingStart; pageIndex < len(*pages); pageIndex++ {
		for lineIndex, line := range (*pages)[pageIndex] {
			for _, token := range strings.Fields(normalizedPromotionText(line.Text())) {
				tokens = append(tokens, tokenPosition{token: token, page: pageIndex, line: lineIndex})
			}
		}
	}
	markerTokens := strings.Fields(investmentDisclaimerEnd)
	markerStart := -1
	for start := 0; start+len(markerTokens) <= len(tokens); start++ {
		matched := true
		for index, token := range markerTokens {
			matched = matched && tokens[start+index].token == token
		}
		if matched {
			markerStart = start
		}
	}
	if markerStart < 0 {
		return
	}
	last := tokens[markerStart+len(markerTokens)-1]
	(*pages)[last.page] = (*pages)[last.page][:last.line+1]
	*pages = (*pages)[:last.page+1]
	if last.page+1 < len(*pageImages) {
		*pageImages = (*pageImages)[:last.page+1]
	}
}

func isNewsdeskEndmatterLine(line StyledLine, articleBodySize float32) bool {
	text := line.Text()
	trimmed, normalized := strings.TrimSpace(text), normalizedPromotionText(strings.TrimSpace(text))
	return strings.HasPrefix(trimmed, "[") || isNewsdeskPublicationDate(trimmed) || strings.HasPrefix(normalized, "куплено на") || strings.HasPrefix(normalized, "этот контент куплен на") || strings.Contains(normalized, "skladchik org") || strings.Contains(normalized, "все самые свежие курсы") || line.Size >= articleBodySize*1.08
}

func isWrappedNewsdeskTeaserLine(line StyledLine, articleBodySize float32) bool {
	if line.Size < articleBodySize*0.9 || line.Size >= articleBodySize*1.08 {
		return false
	}
	text := strings.TrimSpace(line.Text())
	if text == "" || strings.HasPrefix(text, "[") || isNewsdeskPublicationDate(text) {
		return false
	}
	text = strings.TrimRight(text, "»”\"')]")
	r, ok := lastRune(text)
	return !ok || !strings.ContainsRune(".!?…", r)
}

func isNewsdeskPublicationDate(text string) bool {
	parts := strings.Fields(text)
	for index := 0; index+2 < len(parts); index++ {
		dayText := strings.TrimFunc(parts[index], func(character rune) bool { return !unicode.IsDigit(character) })
		day := 0
		for _, character := range dayText {
			if character >= '0' && character <= '9' {
				day = day*10 + int(character-'0')
			}
		}
		datePart := strings.TrimFunc(parts[index+2], func(character rune) bool { return !unicode.IsDigit(character) })
		year := 0
		for _, character := range datePart {
			if character >= '0' && character <= '9' {
				year = year*10 + int(character-'0')
			}
		}
		if day >= 1 && day <= 31 && isRussianMonth(strings.TrimFunc(parts[index+1], func(character rune) bool { return !unicode.IsLetter(character) })) && (strings.Contains(parts[index+2], ":") || (year >= 1900 && year <= 2100)) {
			return true
		}
	}
	return false
}

func stripImagesAboveFirstContentLine(pages [][]StyledLine, pageImages [][]PositionedImage) {
	if len(pages) == 0 || len(pageImages) == 0 {
		return
	}
	var firstContentY *float32
	for _, line := range pages[0] {
		if strings.TrimSpace(line.Text()) != "" {
			y := line.Y
			firstContentY = &y
			break
		}
	}
	if firstContentY == nil {
		return
	}
	kept := pageImages[0][:0]
	for _, image := range pageImages[0] {
		if image.Y == nil || *image.Y <= *firstContentY {
			kept = append(kept, image)
		}
	}
	pageImages[0] = kept
}
