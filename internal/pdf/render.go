package pdf

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const literalMarkdownDisclaimer = "**это не инвестиционные рекомендации**"

func NormalizeArticleHeadingHTML(html, filename string) string {
	first := firstHeading(html)
	var title, body string
	titleLevel := 1
	if first != nil && first.level <= 2 {
		title = "<h2>" + html[first.contentStart:first.contentEnd] + "</h2>"
		body = html[:first.start] + html[first.end:]
		titleLevel = first.level
	} else if isSNMIFilename(filename) {
		if first != nil && first.level == 3 {
			title = "<h2>" + html[first.contentStart:first.contentEnd] + "</h2>"
			body = html[:first.start] + html[first.end:]
			titleLevel = 3
		} else {
			body = html
			titleLevel = 2
		}
	} else {
		display := filenameDisplayTitle(filename)
		if display == "" {
			display = "Document"
		}
		title = "<h2>" + escapeHTML(display) + "</h2>"
		body = html
	}

	body = normalizeSecondaryHeadingLevels(strings.Trim(body, "\n"), 2-titleLevel)
	if isSNMIFilename(filename) {
		body = promoteStandaloneBoldSectionParagraphs(body)
	}
	if title == "" {
		return body
	}
	if body == "" {
		return title
	}
	return title + "\n" + body
}

type headingSpan struct {
	start        int
	contentStart int
	contentEnd   int
	end          int
	level        int
}

func firstHeading(html string) *headingSpan {
	var found *headingSpan
	for level := 1; level <= 6; level++ {
		open, close := fmt.Sprintf("<h%d>", level), fmt.Sprintf("</h%d>", level)
		start := strings.Index(html, open)
		if start < 0 {
			continue
		}
		contentStart := start + len(open)
		relativeEnd := strings.Index(html[contentStart:], close)
		if relativeEnd < 0 {
			continue
		}
		candidate := &headingSpan{start: start, contentStart: contentStart, contentEnd: contentStart + relativeEnd, end: contentStart + relativeEnd + len(close), level: level}
		if found == nil || candidate.start < found.start {
			found = candidate
		}
	}
	return found
}

func normalizeSecondaryHeadingLevels(html string, offset int) string {
	var output strings.Builder
	cursor, previousLevel := 0, 2
	var openLevel *int
	for {
		start, end, sourceLevel, closing, ok := nextHeadingTag(html, cursor)
		if !ok {
			break
		}
		output.WriteString(html[cursor:start])
		replacement := sourceLevel
		if closing {
			if openLevel != nil {
				replacement = *openLevel
				openLevel = nil
			}
		} else {
			desired := min(6, max(3, sourceLevel+offset))
			replacement = max(3, min(desired, previousLevel+1))
			previousLevel = replacement
			level := replacement
			openLevel = &level
		}
		if replacement <= 3 {
			if closing {
				fmt.Fprintf(&output, "</h%d>", replacement)
			} else {
				fmt.Fprintf(&output, "<h%d>", replacement)
			}
		} else if closing {
			output.WriteString("</b></p>")
		} else {
			output.WriteString("<p><b>")
		}
		cursor = end
	}
	output.WriteString(html[cursor:])
	return output.String()
}

func nextHeadingTag(html string, cursor int) (start, end, level int, closing, ok bool) {
	best := -1
	for candidate := 1; candidate <= 6; candidate++ {
		for _, tag := range []struct {
			text    string
			closing bool
		}{{fmt.Sprintf("<h%d>", candidate), false}, {fmt.Sprintf("</h%d>", candidate), true}} {
			relative := strings.Index(html[cursor:], tag.text)
			if relative < 0 || (best >= 0 && cursor+relative >= best) {
				continue
			}
			best, end, level, closing, ok = cursor+relative, cursor+relative+len(tag.text), candidate, tag.closing, true
		}
	}
	return best, end, level, closing, ok
}

func promoteStandaloneBoldSectionParagraphs(html string) string {
	lines := strings.Split(html, "\n")
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		open, close := "", ""
		if strings.HasPrefix(trimmed, "<p><b>") && strings.HasSuffix(trimmed, "</b></p>") {
			open, close = "<p><b>", "</b></p>"
		} else if strings.HasPrefix(trimmed, "<p><strong>") && strings.HasSuffix(trimmed, "</strong></p>") {
			open, close = "<p><strong>", "</strong></p>"
		}
		if open == "" {
			continue
		}
		content := trimmed[len(open) : len(trimmed)-len(close)]
		text := strings.TrimSpace(stripHTMLTags(content))
		runes := []rune(text)
		if len(runes) <= 100 && (len(runes) == 0 || !strings.ContainsRune(".!?;:", runes[len(runes)-1])) {
			tag := "b"
			if strings.Contains(open, "strong") {
				tag = "strong"
			}
			lines[index] = "<h3><" + tag + ">" + content + "</" + tag + "></h3>"
		}
	}
	return strings.Join(lines, "\n")
}

func HTMLToMarkdown(html string) string {
	blocks, quoteBlocks := make([]string, 0), make([]string, 0)
	inQuote := false
	for _, raw := range strings.Split(html, "\n") {
		line := strings.TrimSpace(raw)
		if inner, found := strings.CutPrefix(line, "<blockquote>"); found {
			inQuote = true
			line = inner
		}
		closesQuote := inQuote && strings.HasSuffix(line, "</blockquote>")
		if closesQuote {
			line = strings.TrimSuffix(line, "</blockquote>")
		}
		rendered := htmlBlockToMarkdown(line)
		if rendered != "" {
			if inQuote {
				quoteBlocks = append(quoteBlocks, rendered)
			} else {
				blocks = append(blocks, rendered)
			}
		}
		if closesQuote {
			if len(quoteBlocks) > 0 {
				blocks = append(blocks, "> "+strings.Join(quoteBlocks, "\n>\n> "))
				quoteBlocks = quoteBlocks[:0]
			}
			inQuote = false
		}
	}
	if len(quoteBlocks) > 0 {
		blocks = append(blocks, "> "+strings.Join(quoteBlocks, "\n>\n> "))
	}
	return strings.Join(blocks, "\n\n")
}

func htmlBlockToMarkdown(block string) string {
	for _, heading := range []struct{ tag, prefix string }{{"h1", "## "}, {"h2", "## "}, {"h3", "### "}, {"p", ""}} {
		content, found := strings.CutPrefix(block, "<"+heading.tag+">")
		if !found {
			continue
		}
		content, found = strings.CutSuffix(content, "</"+heading.tag+">")
		if found {
			return heading.prefix + htmlInlineToMarkdown(content)
		}
	}
	return htmlInlineToMarkdown(block)
}

func htmlInlineToMarkdown(input string) string {
	var output strings.Builder
	for cursor := 0; cursor < len(input); {
		remaining := input[cursor:]
		if strings.HasPrefix(remaining, "<img ") {
			if tagEnd := strings.IndexByte(remaining, '>'); tagEnd >= 0 {
				tag := remaining[:tagEnd+1]
				if isSafeInlineJPEGImageMarkup(tag) {
					output.WriteString(tag)
					cursor += len(tag)
					continue
				}
			}
		}
		token, replacement, formatting := "", "", false
		for _, candidate := range []struct {
			token, replacement string
			formatting         bool
		}{
			{"<strong>", "**", true}, {"</strong>", "**", true}, {"<b>", "**", true}, {"</b>", "**", true},
			{"<em>", "_", true}, {"</em>", "_", true}, {"&amp;", "&", false}, {"&lt;", "<", false}, {"&gt;", ">", false},
		} {
			if strings.HasPrefix(remaining, candidate.token) {
				token, replacement, formatting = candidate.token, candidate.replacement, candidate.formatting
				break
			}
		}
		if token != "" {
			if formatting {
				output.WriteString(replacement)
			} else {
				for _, character := range replacement {
					pushMarkdownText(&output, character)
				}
			}
			cursor += len(token)
			continue
		}
		character, size := firstRuneAndSize(remaining)
		pushMarkdownText(&output, character)
		cursor += size
	}
	return output.String()
}

func pushMarkdownText(output *strings.Builder, character rune) {
	if strings.ContainsRune("\\*_`[]<>|", character) {
		output.WriteRune('\\')
	}
	output.WriteRune(character)
}

func normalizeText(input string) string {
	clean := strings.NewReplacer("\x00", "", "\uFFFD", "", "\r\n", "\n", "\r", "\n").Replace(input)
	paragraphs := make([]string, 0)
	current := make([]string, 0)
	for _, rawLine := range strings.Split(clean, "\n") {
		line := strings.Join(strings.Fields(rawLine), " ")
		if line == "" {
			if len(current) > 0 {
				paragraphs = append(paragraphs, strings.Join(current, " "))
				current = current[:0]
			}
		} else {
			current = append(current, line)
		}
	}
	if len(current) > 0 {
		paragraphs = append(paragraphs, strings.Join(current, " "))
	}
	return strings.Join(paragraphs, "\n\n")
}

func TextToSafeHTML(text string) string {
	blocks := make([]string, 0)
	for _, paragraph := range strings.Split(text, "\n\n") {
		if paragraph = strings.TrimSpace(paragraph); paragraph != "" {
			blocks = append(blocks, "<p>"+escapeHTML(paragraph)+"</p>")
		}
	}
	return strings.Join(blocks, "\n")
}

func escapeHTML(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(text)
}

func stripHTMLTags(text string) string {
	var output strings.Builder
	inside := false
	for _, character := range text {
		switch character {
		case '<':
			inside = true
		case '>':
			inside = false
		default:
			if !inside {
				output.WriteRune(character)
			}
		}
	}
	return strings.TrimSpace(output.String())
}

func normalizeTitleForComparison(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	return strings.NewReplacer("и\u0306", "й", "И\u0306", "Й").Replace(text)
}

func styledRunsHTML(runs []StyledRun) string {
	coalesced := make([]StyledRun, 0, len(runs))
	for index := 0; index < len(runs); {
		run := runs[index]
		if strings.TrimSpace(run.Text) == "" && len(coalesced) > 0 && index+1 < len(runs) &&
			coalesced[len(coalesced)-1].Bold == runs[index+1].Bold && coalesced[len(coalesced)-1].Italic == runs[index+1].Italic {
			coalesced[len(coalesced)-1].Text += run.Text + runs[index+1].Text
			index += 2
			continue
		}
		appendRuns(&coalesced, []StyledRun{run})
		index++
	}
	var html strings.Builder
	open := make([]string, 0, 2)
	for _, run := range coalesced {
		tags := make([]string, 0, 2)
		if run.Italic {
			tags = append(tags, "em")
		}
		if run.Bold {
			tags = append(tags, "strong")
		}
		shared := 0
		for shared < len(open) && shared < len(tags) && open[shared] == tags[shared] {
			shared++
		}
		for index := len(open) - 1; index >= shared; index-- {
			html.WriteString("</" + open[index] + ">")
		}
		for _, tag := range tags[shared:] {
			html.WriteString("<" + tag + ">")
		}
		open = tags
		html.WriteString(escapeHTML(run.Text))
	}
	for index := len(open) - 1; index >= 0; index-- {
		html.WriteString("</" + open[index] + ">")
	}
	return html.String()
}

func LinesToHTML(pages [][]StyledLine) string {
	images := make([][]PositionedImage, len(pages))
	return LinesAndImagesToHTML(pages, images)
}

func LinesAndImagesToHTML(pages [][]StyledLine, pageImages [][]PositionedImage) string {
	grouped := make([][]StyledLine, len(pages))
	for index := range pages {
		grouped[index] = append([]StyledLine(nil), pages[index]...)
	}
	mergeWrappedTitleLines(grouped)
	allLines := make([]StyledLine, 0)
	for _, page := range grouped {
		for _, line := range page {
			if strings.TrimSpace(line.Text()) != "" {
				allLines = append(allLines, line)
			}
		}
	}
	if len(allLines) == 0 {
		return ""
	}
	bodySize := bodyTextSize(grouped)
	bodyRightValue, hasBodyRight := bodyRightEdge(grouped, bodySize)
	var bodyRight *float32
	if hasBodyRight {
		bodyRight = &bodyRightValue
	}
	headings := newHeadingInfo(allLines, bodySize)
	builder := pageBlockBuilder{}
	for index, page := range grouped {
		var images []PositionedImage
		if index < len(pageImages) {
			images = pageImages[index]
		}
		builder.processPage(page, images, bodySize, bodyRight, headings)
	}
	builder.flushParagraph()
	return renderDocumentBlocks(builder.blocks)
}

type headingInfo struct {
	candidates map[int]bool
	sizes      []float32
	title      int
}

func newHeadingInfo(lines []StyledLine, bodySize float32) headingInfo {
	candidates := make([]int, 0)
	for index, line := range lines {
		continuesProse := index > 0 && !isHeadingCandidate(lines[index-1], bodySize) && lowercaseProseContinuationShape(lines[index-1], line)
		if !isLiteralMarkdownDisclaimer(line) && !continuesProse && (isHeadingCandidate(line, bodySize) || isOpeningTitleCandidate(line, bodySize, index)) {
			candidates = append(candidates, index)
		}
	}
	set := make(map[int]bool, len(candidates))
	sizes := make([]float32, 0)
	title := -1
	if len(candidates) > 0 {
		title = candidates[0]
	}
	for _, index := range candidates {
		set[index] = true
		if index != title {
			sizes = append(sizes, lines[index].Size)
		}
	}
	sort.Slice(sizes, func(left, right int) bool { return sizes[left] > sizes[right] })
	unique := sizes[:0]
	for _, size := range sizes {
		if len(unique) == 0 || absFloat32(size-unique[len(unique)-1]) >= 0.5 {
			unique = append(unique, size)
		}
	}
	return headingInfo{candidates: set, sizes: unique, title: title}
}

func (info headingInfo) tag(index int, line StyledLine) string {
	if info.title == index {
		return "h2"
	}
	if !info.candidates[index] {
		return ""
	}
	for position, size := range info.sizes {
		if absFloat32(line.Size-size) < 0.5 {
			if position == 0 {
				return "h3"
			}
			return "b"
		}
	}
	return ""
}

type htmlBlock struct {
	tag   string
	runs  []StyledRun
	quote bool
}

type pageBlockBuilder struct {
	blocks           []htmlBlock
	paragraph        []StyledRun
	paragraphQuote   bool
	quoteLeft        *float32
	globalIndex      int
	previousPageLast *StyledLine
}

func (builder *pageBlockBuilder) flushParagraph() {
	if len(builder.paragraph) > 0 {
		builder.blocks = append(builder.blocks, htmlBlock{tag: "p", runs: builder.paragraph, quote: builder.paragraphQuote})
		builder.paragraph = nil
	}
}

func (builder *pageBlockBuilder) pushImage(image PositionedImage) {
	quote := image.QuoteMember || builder.quoteLeft != nil
	builder.blocks = append(builder.blocks, htmlBlock{tag: "img", runs: []StyledRun{{Text: image.HTML}}, quote: quote})
}

func (builder *pageBlockBuilder) processPage(page []StyledLine, pageImages []PositionedImage, bodySize float32, bodyRight *float32, headings headingInfo) {
	images := append([]PositionedImage(nil), pageImages...)
	sort.SliceStable(images, func(left, right int) bool { return compareImageY(images[left].Y, images[right].Y) < 0 })
	lines := make([]StyledLine, 0, len(page))
	for _, line := range page {
		if strings.TrimSpace(line.Text()) != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		builder.flushParagraph()
		for _, image := range images {
			builder.pushImage(image)
		}
		builder.previousPageLast = nil
		return
	}
	baseLeft := lines[0].Left
	for _, line := range lines[1:] {
		baseLeft = min(baseLeft, line.Left)
	}
	first := lines[0]
	quoteContinues := first.Left >= baseLeft+5 && builder.previousPageLast != nil &&
		(builder.previousPageLast.QuoteMember || builder.quoteLeft != nil) &&
		pageBoundaryQuoteContinues(*builder.previousPageLast, first, bodySize, bodyRight)
	continues := quoteContinues || (builder.previousPageLast != nil && pageBoundaryContinues(*builder.previousPageLast, first, bodySize, bodyRight))
	if quoteContinues && builder.quoteLeft == nil {
		quoteLeft := first.Left
		builder.quoteLeft = &quoteLeft
	}
	if quoteContinues && len(builder.paragraph) > 0 {
		builder.paragraphQuote = true
	}
	if !continues {
		builder.flushParagraph()
	}
	builder.processPageLines(lines, images, baseLeft, continues, headings)
	last := lines[len(lines)-1]
	builder.previousPageLast = &last
}

func (builder *pageBlockBuilder) processPageLines(lines []StyledLine, images []PositionedImage, baseLeft float32, continues bool, headings headingInfo) {
	nextImage := 0
	var previous *StyledLine
	for position := range lines {
		line := lines[position]
		for nextImage < len(images) && images[nextImage].Y != nil && *images[nextImage].Y >= line.Y {
			builder.flushParagraph()
			builder.pushImage(images[nextImage])
			nextImage++
		}
		builder.processLine(line, position == 0 && continues, baseLeft, headings, previous)
		previous = &line
	}
	for nextImage < len(images) {
		builder.flushParagraph()
		builder.pushImage(images[nextImage])
		nextImage++
	}
}

func (builder *pageBlockBuilder) processLine(line StyledLine, continuesQuote bool, baseLeft float32, headings headingInfo, previous *StyledLine) {
	if !continuesQuote && builder.quoteLeft != nil && line.Left < *builder.quoteLeft-2 {
		builder.quoteLeft = nil
	}
	// Body paragraphs can be indented too; the notice heading is the only
	// implicit quote start when no extracted rule marker identifies the block.
	if builder.quoteLeft == nil && line.Left >= baseLeft+5 && isTechnicalNoticeHeading(line.Text()) {
		left := line.Left
		builder.quoteLeft = &left
	}
	inQuote := line.QuoteMember || builder.quoteLeft != nil
	index := builder.globalIndex
	builder.globalIndex++
	if isLiteralMarkdownDisclaimer(line) {
		builder.flushParagraph()
		runs := append([]StyledRun(nil), line.Runs...)
		for index := range runs {
			runs[index].Bold = true
		}
		builder.blocks = append(builder.blocks, htmlBlock{tag: "p", runs: runs, quote: inQuote})
		return
	}
	if tag := headings.tag(index, line); tag != "" {
		builder.flushParagraph()
		builder.blocks = append(builder.blocks, htmlBlock{tag: tag, runs: append([]StyledRun(nil), line.Runs...), quote: inQuote})
		return
	}
	hyphenated := previous != nil && hyphenatedLineContinuation(previous.Text(), line.Text())
	paragraphBreak := previous != nil && largeGapStartsParagraph(*previous, line) && !hyphenated
	if len(builder.paragraph) > 0 && (paragraphBreak || builder.paragraphQuote != inQuote) {
		builder.flushParagraph()
	}
	if len(builder.paragraph) == 0 {
		builder.paragraphQuote = inQuote
	}
	pushLineSeparator(&builder.paragraph, line.Runs)
	appendRuns(&builder.paragraph, line.Runs)
}

func isTechnicalNoticeHeading(text string) bool {
	normalized := strings.ToLower(strings.Join(strings.Fields(text), " "))
	return strings.HasPrefix(normalized, "традиционные технические предуведомления:")
}

func compareImageY(left, right *float32) int {
	if left != nil && right != nil {
		if *left > *right {
			return -1
		}
		if *left < *right {
			return 1
		}
		return 0
	}
	if left != nil {
		return -1
	}
	if right != nil {
		return 1
	}
	return 0
}

func renderDocumentBlocks(blocks []htmlBlock) string {
	output := make([]string, 0, len(blocks))
	for index := 0; index < len(blocks); {
		block := blocks[index]
		if block.tag == "img" {
			if len(block.runs) > 0 {
				output = append(output, block.runs[0].Text)
			}
			index++
		} else if block.quote {
			output = append(output, renderQuoteBlocks(blocks, &index))
		} else {
			output = append(output, renderHeadingOrBlock(block.tag, block.runs))
			index++
		}
	}
	return strings.Join(output, "\n")
}

func renderQuoteBlocks(blocks []htmlBlock, index *int) string {
	quote := make([]string, 0)
	for *index < len(blocks) && blocks[*index].quote {
		block := blocks[*index]
		if block.tag == "img" {
			if len(block.runs) > 0 {
				quote = append(quote, block.runs[0].Text)
			}
		} else {
			quote = append(quote, renderHeadingOrBlock(block.tag, block.runs))
		}
		*index = *index + 1
	}
	return "<blockquote>" + strings.Join(quote, "\n") + "</blockquote>"
}

func renderHeadingOrBlock(tag string, runs []StyledRun) string {
	if tag == "b" {
		body := append([]StyledRun(nil), runs...)
		for index := range body {
			body[index].Bold = false
		}
		return "<p><b>" + styledRunsHTML(body) + "</b></p>"
	}
	return "<" + tag + ">" + styledRunsHTML(runs) + "</" + tag + ">"
}

func isLiteralMarkdownDisclaimer(line StyledLine) bool {
	return strings.TrimSpace(line.Text()) == literalMarkdownDisclaimer
}

func absFloat32(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}

func firstRuneAndSize(text string) (rune, int) {
	return utf8.DecodeRuneInString(text)
}
