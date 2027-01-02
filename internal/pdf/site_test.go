package pdf

import (
	"strings"
	"testing"
)

func siteTestLine(text string, size, left, y float32) StyledLine {
	return StyledLine{Runs: []StyledRun{{Text: text}}, Size: size, Left: left, Right: left + float32(len([]rune(text)))*6, Y: y}
}

func TestFilenameTitleAndPromotionClassification(t *testing.T) {
	if got := filenameDisplayTitle(`/books/Some title [skladchik.org].pdf`); got != "Some title" {
		t.Fatalf("filenameDisplayTitle() = %q", got)
	}
	if got := classifyPromotion("ordinary.pdf", "Join the club for details"); got != "promotional" {
		t.Fatalf("classifyPromotion() = %q", got)
	}
	if got := classifyPromotion("ordinary.pdf", "Обычная публикация"); got != "publish" {
		t.Fatalf("classifyPromotion() = %q", got)
	}
	if got := classifyPromotion("ordinary.pdf", "Заголовок статьи\n\nАвтор называет это «FOMO-реклама» и обсуждает мотивы."); got != "publish" {
		t.Fatalf("classifyPromotion() marked an article's discussion of advertising as promotional: %q", got)
	}
	for _, firstPage := range []string{
		"Реклама\nПодпишитесь на наш сервис",
		"Реклама: подпишитесь на наш сервис",
		"Реклама. Подпишитесь на наш сервис",
	} {
		if got := classifyPromotion("ordinary.pdf", firstPage); got != "promotional" {
			t.Errorf("classifyPromotion(%q) = %q, want promotional", firstPage, got)
		}
	}
}

func TestSkladchikPromotionPredicatesAndPageRemoval(t *testing.T) {
	if !isSkladchikPromotion("SKLADCHIK.ORG — Ты ещё не в клубе?\nЧто такое клуб складчик") {
		t.Fatal("wrapped promotion with all signals was not recognized")
	}
	if isSkladchikPromotion("skladchik.ORG and Ты еще не в Клубе?") {
		t.Fatal("incomplete promotion was recognized")
	}
	if !isSkladchikPurchasePromotion("КУПЛЕНО НА\n\nskladchik.ORG") || isSkladchikPurchasePromotion("Article text mentions skladchik.ORG") {
		t.Fatal("purchase promotion boundary did not match")
	}

	pages := [][]StyledLine{
		{siteTestLine("КУПЛЕНО НА", 12, 0, 100), siteTestLine("skladchik.ORG", 12, 0, 80)},
		{siteTestLine("Article title", 20, 0, 100), siteTestLine("Article body remains.", 12, 0, 80)},
	}
	pageImages := [][]PositionedImage{{{HTML: "ad image"}}, {{HTML: "article image"}}}
	removeSkladchikAdPages(&pages, &pageImages)
	if len(pages) != 1 || pages[0][0].Text() != "Article title" || len(pageImages) != 1 || pageImages[0][0].HTML != "article image" {
		t.Fatalf("ad removal lost alignment: pages=%#v images=%#v", pages, pageImages)
	}
}

func TestSponsrAndCrimsonPreambleCleanup(t *testing.T) {
	page := []StyledLine{
		siteTestLine("Sponsr", 12, 0, 300),
		siteTestLine("19 нояб 10:49", 10, 0, 280),
		siteTestLine("1 минута", 10, 0, 260),
		siteTestLine("[A sufficiently long article headline starts here]", 22, 0, 220),
		siteTestLine("Article body follows.", 12, 0, 180),
	}
	stripSponsrPreamble(&page)
	if len(page) != 2 || !strings.HasPrefix(page[0].Text(), "[") {
		t.Fatalf("Sponsr preamble remained: %#v", page)
	}

	page = []StyledLine{
		siteTestLine("Кримсон Аналитика – CrimsonAnalytics", 22, 0, 400),
		siteTestLine("19 нояб 10:49", 10, 0, 380),
		siteTestLine("1 минута", 10, 0, 360),
		siteTestLine("[Новостной деск] Последствия ударов по Крымскому мосту", 22, 0, 320),
		siteTestLine("Сразу к делу, дорогие коллеги.", 12, 0, 280),
	}
	stripCrimsonAnalyticsPreamble(&page)
	if len(page) != 2 || !strings.HasPrefix(page[0].Text(), "[") {
		t.Fatalf("CrimsonAnalytics preamble remained: %#v", page)
	}
	pages := [][]StyledLine{{siteTestLine("Кримсон Аналитика – CrimsonAnalytics", 12, 0, 10), siteTestLine("Article mention: CrimsonAnalytics", 12, 0, 5)}}
	stripSponsrBranding(pages)
	if len(pages[0]) != 1 || pages[0][0].Text() != "Article mention: CrimsonAnalytics" {
		t.Fatalf("branding cleanup removed article text or kept branding: %#v", pages[0])
	}
}

func TestSponsrPreambleKeepsAmbiguousContentAndStripsBrandingOnly(t *testing.T) {
	ambiguous := []StyledLine{siteTestLine("sponsr", 24, 0, 100), siteTestLine("Short text", 12, 0, 80)}
	stripSponsrPreamble(&ambiguous)
	if len(ambiguous) != 2 {
		t.Fatalf("ambiguous Sponsr title removed content: %#v", ambiguous)
	}
	pages := [][]StyledLine{{
		siteTestLine("Article before branding.", 12, 0, 100),
		siteTestLine("Кримсон Аналитика — CrimsonAnalytics", 9, 0, 80),
		siteTestLine("Article after branding.", 12, 0, 60),
		siteTestLine("The article mentions Кримсон Аналитика — CrimsonAnalytics in context.", 12, 0, 40),
	}}
	stripSponsrBranding(pages)
	text := []string{pages[0][0].Text(), pages[0][1].Text(), pages[0][2].Text()}
	joined := strings.Join(text, "\n")
	if strings.Count(joined, "Кримсон Аналитика — CrimsonAnalytics") != 1 || !strings.Contains(joined, "Article before branding.") || !strings.Contains(joined, "Article after branding.") || !strings.Contains(joined, "mentions Кримсон Аналитика") {
		t.Fatalf("branding cleanup changed the wrong lines: %#v", pages[0])
	}
}

func TestSponsrTitleRepairDropsLeadingPublicationMetadataOnly(t *testing.T) {
	title := "[Publication] A long title"
	article := "Сразу к делу, коллеги."
	laterMetadataMention := "На 11 июля 2024 года анализ занял 54 минуты."
	extracted := ExtractedText{
		FullText:  title + "\n\n11 июля 2024\n\n54 минуты\n\n" + article + "\n\n" + laterMetadataMention,
		FirstPage: title + "\n11 июля 2024\n54 минуты\n" + article,
		HTML:      "<h2><strong>" + title + "</strong></h2>\n<p>11 июля 2024</p>\n<blockquote><p>54 минуты</p></blockquote>\n<p>" + article + "</p>\n<p>" + laterMetadataMention + "</p>",
	}
	repairSponsrTitleFromFilename(title+" [sklad.pdf", &extracted)
	if !strings.HasPrefix(extracted.HTML, "<h2><strong>"+title+"</strong></h2>") || strings.Contains(extracted.HTML, "<p>11 июля 2024</p>") || strings.Contains(extracted.HTML, "<blockquote><p>54 минуты</p>") {
		t.Fatalf("leading Sponsr metadata remained: %s", extracted.HTML)
	}
	if !strings.Contains(extracted.HTML, article) || !strings.Contains(extracted.HTML, laterMetadataMention) {
		t.Fatalf("article or later date mention was removed: %s", extracted.HTML)
	}
	if strings.Contains(extracted.FullText, "\n11 июля 2024\n") || strings.Contains(extracted.FirstPage, "\n54 минуты\n") || !strings.Contains(extracted.Markdown, laterMetadataMention) {
		t.Fatalf("text/Markdown metadata cleanup mismatch: %#v", extracted)
	}
}

func TestSponsrMetadataDetectionKeepsLongBodyWithDateAndTime(t *testing.T) {
	metadata := "17 янв 2024 12:45"
	if !isSponsrPublicationMetadata(metadata) {
		t.Fatalf("short publication timestamp was not recognized: %q", metadata)
	}
	body := strings.Repeat("Обычный текст статьи продолжается дальше. ", 12) + "В январе 2024 года встреча закончилась в 12:45."
	if got := removeLeadingSponsrMetadataFromText(body); got != body {
		t.Fatalf("long article paragraph was removed as publication metadata: got %q", got)
	}

	body = "Встреча 17 янв 2024 в 12:45 началась."
	if isSponsrPublicationMetadata(body) {
		t.Fatalf("short body paragraph was classified as publication metadata: %q", body)
	}
	title := "[Publication] A long title"
	extracted := ExtractedText{
		FullText:  title + "\n\n" + body,
		FirstPage: title + "\n" + body,
		HTML:      "<h2><strong>" + title + "</strong></h2>\n<p>" + body + "</p>",
	}
	repairSponsrTitleFromFilename(title+" [sklad.pdf", &extracted)
	if !strings.Contains(extracted.FullText, body) || !strings.Contains(extracted.FirstPage, body) || !strings.Contains(extracted.HTML, "<p>"+body+"</p>") {
		t.Fatalf("date/time body paragraph was removed from Sponsr output: %#v", extracted)
	}
}

func TestSNMITimestampRemovalOnlyTouchesLeadingPublicationMetadata(t *testing.T) {
	extracted := ExtractedText{
		FullText:  "04.12.2026 12:12\n\nArticle title\n\nBody dated 03.12.2026 09:15",
		HTML:      "<img src=\"data:image/jpeg;base64,AQID\" alt=\"\" width=\"1\" height=\"1\">\n<p>04.12.2026 12:12</p>\n<h2>Article title</h2>\n<p>Body dated 03.12.2026 09:15</p>",
		Markdown:  "04.12.2026 12:12\n\n## Article title\n\nBody dated 03.12.2026 09:15",
		FirstPage: "04.12.2026 12:12\nArticle title\nBody dated 03.12.2026 09:15",
		PageCount: 1,
	}
	removeSNMIPublicationTimestamp("2026-12-04 [skladchik.org].pdf", &extracted)
	if extracted.FullText != "Article title\n\nBody dated 03.12.2026 09:15" || extracted.FirstPage != "Article title\nBody dated 03.12.2026 09:15" {
		t.Fatalf("leading SNMI timestamp remained: %#v", extracted)
	}
	if strings.Contains(extracted.HTML, "04.12.2026 12:12") || !strings.Contains(extracted.HTML, "Body dated 03.12.2026 09:15") {
		t.Fatalf("SNMI HTML cleanup changed unrelated content: %s", extracted.HTML)
	}

	preserved := ExtractedText{FullText: "Article title\n\nPublished 04.12.2026 12:12", HTML: "<h2>Article title</h2>\n<p>Published 04.12.2026 12:12</p>"}
	removeSNMIPublicationTimestamp("regular-publication.pdf", &preserved)
	if !strings.Contains(preserved.FullText, "Published 04.12.2026 12:12") {
		t.Fatalf("timestamp inside content was removed: %#v", preserved)
	}
}

func TestSponsrFilenameRestoresAnExpandedArticleTitle(t *testing.T) {
	extracted := ExtractedText{
		FullText:  "[A clear title]\n\n[A clear title] with a longer headline\n\nэто не инвестиционные рекомендации\n\nBody paragraph.",
		FirstPage: "[A clear title]\n[A clear title] with a longer headline\nэто не инвестиционные рекомендации",
		HTML:      "<h2><strong>[A clear title]</strong></h2>\n<p>[A clear title] with a longer headline</p>\n<p><strong>**это не инвестиционные рекомендации**</strong></p>\n<p>Body paragraph.</p>",
	}
	repairSponsrTitleFromFilename("[A clear title].pdf", &extracted)
	if !strings.HasPrefix(extracted.HTML, "<h2>[A clear title] with a longer headline</h2>") || strings.Count(extracted.HTML, "[A clear title] with a longer headline") != 1 {
		t.Fatalf("expanded Sponsr title was not retained once: %s", extracted.HTML)
	}
	if !strings.HasPrefix(extracted.Markdown, "## \\[A clear title\\] with a longer headline") || !strings.HasPrefix(extracted.FullText, "[A clear title] with a longer headline") || strings.Count(extracted.FullText, "[A clear title]") != 1 {
		t.Fatalf("Sponsr output was not rebased: %#v", extracted)
	}
}

func TestTrailingSponsrNavigationAndImageTrimming(t *testing.T) {
	pages := [][]StyledLine{{
		siteTestLine("Article body remains.", 12, 0, 300),
		siteTestLine("Данный документ не является личной инвестиционной рекомендацией", 12, 0, 200),
		siteTestLine("Related article navigation", 12, 0, 100),
	}}
	pageImages := [][]PositionedImage{{{HTML: "before"}, {HTML: "after"}}}
	pageImages[0][0].Y = floatPointer(250)
	pageImages[0][1].Y = floatPointer(90)
	stripTrailingSponsrNavigation(&pages, &pageImages)
	if len(pages[0]) != 2 || pages[0][1].Text() != "Данный документ не является личной инвестиционной рекомендацией" {
		t.Fatalf("trailing navigation was not cut with image alignment: %#v %#v", pages, pageImages)
	}

	pages = [][]StyledLine{{siteTestLine("Article title", 20, 0, 200), siteTestLine("Body", 12, 0, 100)}}
	pageImages = [][]PositionedImage{{{Y: floatPointer(250), HTML: "above"}, {Y: floatPointer(150), HTML: "below"}, {HTML: "unplaced"}}}
	stripImagesAboveFirstContentLine(pages, pageImages)
	if len(pageImages[0]) != 2 || pageImages[0][0].HTML != "below" || pageImages[0][1].HTML != "unplaced" {
		t.Fatalf("images above first content line were not removed: %#v", pageImages[0])
	}
}

func TestNewsdeskNavigationCutoffKeepsEarlierImagesAndProse(t *testing.T) {
	article := siteTestLine("Article ending remains.", 12, 0, 130)
	marker := siteTestLine("Пропуск на новостной деск", 20, 0, 100)
	teasers := siteTestLine("[Кофе с банкиром] Article one [Новостной деск] Article two", 14, 0, 80)
	date := siteTestLine("21 февр 12:00", 10, 0, 70)
	pages := [][]StyledLine{{article}, {marker, teasers, date}, {siteTestLine("02 мар 00:47", 10, 0, 50)}}
	images := [][]PositionedImage{
		{{Y: floatPointer(150), HTML: "article image"}},
		{{Y: floatPointer(110), HTML: "before marker"}, {Y: floatPointer(90), HTML: "after marker"}},
		{{Y: floatPointer(80), HTML: "trailing image"}},
	}
	stripTrailingSponsrNavigation(&pages, &images)
	if len(pages) != 2 || len(pages[1]) != 0 || len(images) != 2 || len(images[1]) != 1 || images[1][0].HTML != "before marker" {
		t.Fatalf("Newsdesk cutoff did not retain only article-side content: pages=%#v images=%#v", pages, images)
	}
	if !strings.Contains(pages[0][0].Text(), "Article ending remains.") {
		t.Fatalf("article prose was removed: %#v", pages)
	}

	pages = [][]StyledLine{{article}, {marker, teasers, siteTestLine("Article prose continues here.", 12, 0, 75), date}}
	images = [][]PositionedImage{{}, {}}
	stripTrailingSponsrNavigation(&pages, &images)
	if len(pages) != 2 || len(pages[1]) != 4 || !strings.Contains(pages[1][2].Text(), "Article prose continues") {
		t.Fatalf("Newsdesk marker was cut despite continuing prose: %#v", pages)
	}
}

func TestNewsdeskDateAndWrappedTeaserPredicates(t *testing.T) {
	if !isNewsdeskPublicationDate("05 нояб 15:53") || !isNewsdeskPublicationDate("05 ноября 2026") {
		t.Fatal("valid Russian publication dates were not recognized")
	}
	if isNewsdeskPublicationDate("32 нояб 15:53") || isNewsdeskPublicationDate("05 unknown 2026") {
		t.Fatal("invalid publication date was recognized")
	}
	if !isWrappedNewsdeskTeaserLine(siteTestLine("A teaser sentence still continues", 12, 0, 10), 12) {
		t.Fatal("wrapped teaser continuation was rejected")
	}
	if isWrappedNewsdeskTeaserLine(siteTestLine("A completed sentence.", 12, 0, 10), 12) {
		t.Fatal("completed prose was treated as wrapped teaser text")
	}
}

func floatPointer(value float32) *float32 { return &value }
