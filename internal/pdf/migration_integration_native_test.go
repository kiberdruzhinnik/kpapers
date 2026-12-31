//go:build pdf_oxide_native && cgo

package pdf

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

const migrationFixtureMaximumBytes = 25 * 1024 * 1024

func readMigrationFixture(t *testing.T, name string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("read migration fixture %s: %v", name, err)
	}
	return content
}

func processMigrationFixture(t *testing.T, name, filename string) ExtractedText {
	t.Helper()
	extracted, _, err := ProcessPDF(filename, readMigrationFixture(t, name), migrationFixtureMaximumBytes, OutputPublication)
	if err != nil {
		t.Fatalf("process migration fixture %s: %v", name, err)
	}
	return extracted
}

func TestNativeHyphenReconstructionPreservesNumericHyphen(t *testing.T) {
	extracted := processMigrationFixture(t,
		"pdf-hyphen-reconstruction/20250514-khrustalny-drakon.pdf",
		"20250514 - Хрустальный дракон объясняет, почему СМИ вынуждены врать.pdf")
	for name, content := range map[string]string{
		"full text": extracted.FullText,
		"HTML":      extracted.HTML,
		"Markdown":  extracted.Markdown,
	} {
		if !strings.Contains(content, "18-летняя") || strings.Contains(content, "18летняя") {
			t.Errorf("%s did not preserve the numeric hyphen", name)
		}
	}
}

func TestNativeImageExamplesPreservePlacement(t *testing.T) {
	t.Run("Russian list vector chart", func(t *testing.T) {
		const filename = "2026.11.05 192688 [Новостной деск] Апдейты по бумагам «Русского списка» [skladchik.org].pdf"
		content := readMigrationFixture(t, "pdf-image-extraction/2026-11-05-russian-list.pdf")
		document, err := OpenDocument(content)
		if err != nil {
			t.Fatalf("open Russian list fixture: %v", err)
		}
		defer document.Close()
		reader := document.reader.(nativeDocument)
		images, err := reader.document.Images(12)
		if err != nil {
			t.Fatalf("read page 13 images: %v", err)
		}
		if len(images) != 0 {
			t.Fatalf("page 13 image objects = %d, want vector-only chart", len(images))
		}
		extracted, _, err := ProcessPDF(filename, content, migrationFixtureMaximumBytes, OutputPublication)
		if err != nil {
			t.Fatalf("process Russian list fixture: %v", err)
		}
		if extracted.PageCount != 27 || !strings.Contains(extracted.FullText, "finance.yahoo.com/news/france-approves-proposal-0055-161418750.html") {
			t.Fatalf("Russian list page count or repaired URL mismatch: pages=%d", extracted.PageCount)
		}
		if !strings.Contains(extracted.FullText, "Для простоты на графике три индекса") {
			t.Fatal("page 13 chart introduction was lost")
		}
		intro := strings.Index(extracted.HTML, "Для простоты на графике три индекса")
		legend := strings.Index(extracted.HTML, "желтый")
		if intro < 0 || legend <= intro {
			t.Fatal("page 13 chart text order changed")
		}
		chart := extracted.HTML[intro:legend]
		if !strings.Contains(chart, "<img src=\"data:image/jpeg;base64,") || !strings.Contains(chart, "width=\"1033\" height=\"458\"") {
			t.Fatal("page 13 vector chart was not embedded between its introduction and legend")
		}
		assertMatchesManualPDFExample(t, extracted.Markdown, "2026-11-05-russian-list.md")
	})

	t.Run("Crimean bridge chart", func(t *testing.T) {
		const filename = "2026.11.19 195811 [Новостной деск] Последствия ударов по Крымскому мосту [skladchik.org].pdf"
		content := readMigrationFixture(t, "pdf-image-extraction/2026-11-19-crimean-bridge.pdf")
		document, err := OpenDocument(content)
		if err != nil {
			t.Fatalf("open Crimean bridge fixture: %v", err)
		}
		defer document.Close()
		reader := document.reader.(nativeDocument)
		images, err := reader.document.Images(13)
		if err != nil {
			t.Fatalf("read page 14 images: %v", err)
		}
		if len(images) != 1 {
			t.Fatalf("page 14 image objects = %d, want 1", len(images))
		}
		extracted, _, err := ProcessPDF(filename, content, migrationFixtureMaximumBytes, OutputPublication)
		if err != nil {
			t.Fatalf("process Crimean bridge fixture: %v", err)
		}
		if extracted.PageCount != 23 {
			t.Fatalf("page count = %d, want 23", extracted.PageCount)
		}
		title := strings.Index(extracted.HTML, "контуры «плана Кушнера»")
		if title < 0 || strings.Contains(extracted.HTML[:title], "<img ") {
			t.Fatal("masthead image appears before the full article title")
		}
		intro := strings.Index(extracted.HTML, "Кстати, тут ваш покорный слуга натолкнулся на интересный инструмент")
		caption := strings.Index(extracted.HTML, "TradingView: LSE.")
		if intro < 0 || caption <= intro {
			t.Fatal("chart introduction and caption order changed")
		}
		chart := extracted.HTML[intro:caption]
		if !strings.Contains(chart, "<img src=\"data:image/jpeg;base64,") || !strings.Contains(chart, "width=\"1200\" height=\"533\"") {
			t.Fatal("page 14 chart image was not embedded between its introduction and caption")
		}
		markdownIntro := strings.Index(extracted.Markdown, "Кстати, тут ваш покорный слуга натолкнулся на интересный инструмент")
		markdownCaption := strings.Index(extracted.Markdown, "TradingView: LSE.")
		if markdownIntro < 0 || markdownCaption <= markdownIntro || !strings.Contains(extracted.Markdown[markdownIntro:markdownCaption], "data:image/jpeg;base64,") {
			t.Fatal("Markdown chart image order changed")
		}
		assertMatchesManualPDFExample(t, extracted.Markdown, "2026-11-19-crimean-bridge.md")
	})
}

func assertMatchesManualPDFExample(t *testing.T, markdown, name string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "docs", "examples", "pdf-image-extraction", name))
	if err != nil {
		t.Fatalf("read manual PDF example %s: %v", name, err)
	}
	_, want, found := strings.Cut(string(content), "\n\n")
	if !found {
		t.Fatalf("manual PDF example %s did not contain its review note", name)
	}
	if got, want := strings.TrimSpace(markdown), strings.TrimSpace(want); got != want {
		t.Fatalf("generated Markdown differs from docs/examples/%s", name)
	}
}

func TestNativePageContinuationJoinsAcrossBoundary(t *testing.T) {
	extracted := processMigrationFixture(t,
		"pdf-page-continuations/reuters-imagearium-20250513.pdf",
		"20250513 - Изображариум доктора Рёйтерса верно служит империи амнезий.pdf")
	const phrase = "поглотило вечное проклятие Востока — вечная варварская угроза"
	if !strings.Contains(extracted.FullText, phrase) {
		t.Fatal("page continuation was not joined in full text")
	}
	if !strings.Contains(extracted.HTML, phrase) || strings.Contains(extracted.HTML, "проклятие</p>") {
		t.Fatal("page continuation was not joined in HTML")
	}
	if !strings.Contains(extracted.Markdown, phrase) {
		t.Fatal("page continuation was not joined in Markdown")
	}
}

func TestNativeCrimsonSpacingMatchesRustBaseline(t *testing.T) {
	content := readMigrationFixture(t, "sponsr-trailing-promotion/crimsonanalytics.pdf")
	extracted, _, err := ProcessPDF("crimsonanalytics.pdf", content, migrationFixtureMaximumBytes, OutputPublication)
	if err != nil {
		t.Fatalf("process CrimsonAnalytics fixture: %v", err)
	}
	wants := []string{
		"коллег/работодателей /HR-на это всё",
		"с фиксированным доходом \"/bond-like instruments",
	}
	missing := false
	for _, want := range wants {
		if !strings.Contains(extracted.FullText, want) {
			t.Errorf("baseline spacing %q is missing", want)
			missing = true
		}
	}
	if !missing {
		return
	}
	document, err := OpenDocument(content)
	if err != nil {
		t.Fatalf("open CrimsonAnalytics fixture for spacing diagnostics: %v", err)
	}
	defer document.Close()
	reader, ok := document.reader.(nativeDocument)
	if !ok {
		t.Fatal("native reader was not installed")
	}
	var snapshots []string
	pageCount, err := document.PageCount()
	if err != nil {
		t.Fatalf("read CrimsonAnalytics page count: %v", err)
	}
	for pageIndex := 0; pageIndex < pageCount; pageIndex++ {
		page, err := document.ExtractPage(pageIndex)
		if err != nil {
			t.Fatalf("read CrimsonAnalytics page %d: %v", pageIndex+1, err)
		}
		sourcePage, sourceErr := reader.recovery.sourcePage(content, pageIndex)
		if sourceErr != nil {
			t.Fatalf("read CrimsonAnalytics source page %d: %v", pageIndex+1, sourceErr)
		}
		nativeMarkdown, markdownErr := reader.document.ToMarkdown(pageIndex)
		if markdownErr != nil {
			t.Fatalf("read CrimsonAnalytics native Markdown page %d: %v", pageIndex+1, markdownErr)
		}
		for _, line := range page.Lines {
			if !strings.Contains(line.Text, "работодателей") && !strings.Contains(line.Text, "фиксированным доходом") {
				continue
			}
			words := make([]string, 0, len(line.Words))
			for _, word := range line.Words {
				characters := make([]string, 0, len(word.Chars))
				for _, character := range word.Chars {
					characters = append(characters, fmt.Sprintf("%q@(%g,%g)", character.Char, character.BBox.X, character.BBox.Width))
				}
				words = append(words, fmt.Sprintf("%q@(%g,%g,%g) chars=%q", word.Text, word.BBox.X, word.BBox.Y, word.BBox.Width, characters))
			}
			snapshots = append(snapshots, fmt.Sprintf("page %d line %q words %q", pageIndex+1, line.Text, words))
			for _, word := range line.Words {
				if !strings.Contains(word.Text, "работодателей") && !strings.Contains(word.Text, "доходом") {
					continue
				}
				needle := "работодателей"
				if strings.Contains(word.Text, "доходом") {
					needle = "доходом"
				}
				compactSource := compactRunes([]rune(sourcePage.Text()))
				wordCompact := compactRunes([]rune(word.Text))
				start, matches := uniqueRuneSubstring(compactSource, wordCompact)
				sourceWord := ""
				if matches == 1 {
					sourceRunes := []rune(sourcePage.Text())
					positions := make([]int, 0, len(sourceRunes))
					for index, character := range sourceRunes {
						if !unicode.IsSpace(character) {
							positions = append(positions, index)
						}
					}
					sourceWord = sourceWordSlice(sourceRunes, positions, start, start+len(wordCompact))
				}
				candidate, candidateOK := recoveredWordFromSourceGlyphs(sourcePage, line, word)
				var nearbyGlyphs []string
				for _, flipY := range []bool{false, true} {
					for _, glyph := range sourcePage.Glyphs {
						box := sourceGlyphBox(glyph, sourcePage.MediaBox, flipY)
						centerX := float64(box.X + box.Width/2)
						centerY := float64(box.Y + box.Height/2)
						if centerX < float64(word.BBox.X)-8 || centerX > float64(word.BBox.Right())+8 ||
							centerY < float64(line.BBox.Y)-8 || centerY > float64(line.BBox.Bottom())+8 {
							continue
						}
						nearbyGlyphs = append(nearbyGlyphs, fmt.Sprintf("flip=%t %q@(%0.2f,%0.2f w=%0.2f advance=%0.2f)",
							flipY, glyph.Text, centerX, centerY, float64(box.Width), glyph.Advance))
					}
				}
				snapshots = append(snapshots, fmt.Sprintf("page %d source text near word=%q source word=%q glyph candidate=%q/%t",
					pageIndex+1, recoveryTestExcerpt(sourcePage.Text(), needle), sourceWord, candidate, candidateOK)+
					fmt.Sprintf(" nearby source glyphs=%q native Markdown near word=%q", nearbyGlyphs, recoveryTestExcerpt(nativeMarkdown, needle)))
			}
		}
	}
	t.Fatalf("native lines around missing spaces: %s", strings.Join(snapshots, " | "))
}

func TestNativePageLeakCleanupRemovesPromotionAndLabels(t *testing.T) {
	content := readMigrationFixture(t, "pdf-page-leaks/evangelie-three-management-errors.pdf")
	document, err := OpenDocument(content)
	if err != nil {
		t.Fatalf("open page leak fixture: %v", err)
	}
	defer document.Close()
	reader, ok := document.reader.(nativeDocument)
	if !ok {
		t.Fatal("native reader was not installed")
	}
	pageCount, err := document.PageCount()
	if err != nil {
		t.Fatalf("read page count: %v", err)
	}
	if pageCount != 9 {
		t.Fatalf("page count = %d, want 9", pageCount)
	}
	promotionPages := 0
	promotionImageCount := 0
	for index := 0; index < pageCount; index++ {
		lines, err := reader.document.ExtractTextLines(index)
		if err != nil {
			t.Fatalf("read page %d text: %v", index+1, err)
		}
		var text strings.Builder
		for _, line := range lines {
			text.WriteString(line.Text)
			text.WriteByte(' ')
		}
		images, err := reader.document.Images(index)
		if err != nil {
			t.Fatalf("read page %d images: %v", index+1, err)
		}
		if strings.Contains(text.String(), "Этот контент") && strings.Contains(text.String(), "Что такое Клуб") {
			promotionPages++
			promotionImageCount = len(images)
		}
	}
	if promotionPages != 1 || promotionImageCount != 2 {
		t.Fatalf("raw promotion pages/images = %d/%d, want 1/2", promotionPages, promotionImageCount)
	}
	extracted := processMigrationFixture(t, "pdf-page-leaks/evangelie-three-management-errors.pdf", "evangelie-three-management-errors.pdf")
	for name, content := range map[string]string{
		"full text": extracted.FullText,
		"HTML":      extracted.HTML,
		"Markdown":  extracted.Markdown,
	} {
		for _, phrase := range []string{"Есть один скрин деловой переписки", "Лично я, ув. друзья", "1,48 км", "20-тысячным"} {
			if !strings.Contains(content, phrase) {
				t.Errorf("%s lost article phrase %q", name, phrase)
			}
		}
		for _, phrase := range []string{"skladchik.ORG", "Что такое Клуб", "Ты еще не в Клубе"} {
			if strings.Contains(content, phrase) {
				t.Errorf("%s retained promotion phrase %q", name, phrase)
			}
		}
		for page := 1; page <= 8; page++ {
			if strings.Contains(content, fmt.Sprintf("\n%d\n", page)) {
				t.Errorf("%s retained page label %d", name, page)
			}
		}
	}
	if strings.Count(extracted.Markdown, "<img ") != 1 || strings.Contains(extracted.HTML, "<blockquote>") {
		t.Fatal("page leak cleanup changed image count or added a quote block")
	}
}

func TestNativeSNMIPublicationTimestampCleanup(t *testing.T) {
	for _, example := range []struct {
		fixture, filename, timestamp, title, subtitle string
	}{
		{"snmi-publication-metadata/2026-12-04-skladchik.pdf", "2026-12-04 [skladchik.org].pdf", "04.12.2026 12:12", "Калининградский тейк", "Литва уже колеблется"},
		{"snmi-publication-metadata/2026-11-05-skladchik.pdf", "2026-11-05 [skladchik.org].pdf", "05.11.2026 12:12", "Поражение Трампа", "Трамп и поражение"},
	} {
		extracted := processMigrationFixture(t, example.fixture, example.filename)
		if strings.Contains(extracted.FullText, example.timestamp) || strings.Contains(extracted.FirstPage, example.timestamp) ||
			strings.Contains(extracted.HTML, example.timestamp) || strings.Contains(extracted.Markdown, example.timestamp) {
			t.Errorf("leading timestamp %q remained in output", example.timestamp)
		}
		for name, content := range map[string]string{"full text": extracted.FullText, "HTML": extracted.HTML, "Markdown": extracted.Markdown} {
			if !strings.Contains(content, example.title) || !strings.Contains(content, example.subtitle) {
				t.Errorf("%s lost publication title/subtitle", name)
			}
		}
	}
	value := "04.12.2026 12:12"
	extracted := ExtractedText{
		FullText:  "Article title\n\nPublished " + value,
		HTML:      "<h2>Article title</h2>\n<p>Published " + value + "</p>",
		Markdown:  "## Article title\n\nPublished " + value,
		FirstPage: "Article title\nPublished " + value,
		PageCount: 1,
	}
	removeSNMIPublicationTimestamp("2026-12-04 [skladchik.org].pdf", &extracted)
	if !strings.Contains(extracted.FullText, value) || !strings.Contains(extracted.HTML, value) {
		t.Fatal("nonleading timestamp was removed")
	}
	nonSNMI := ExtractedText{FullText: value + "\n\nArticle title", HTML: "<h2>" + value + "</h2>\n<p>Article title</p>", Markdown: "## " + value + "\n\nArticle title", FirstPage: value + "\nArticle title", PageCount: 1}
	removeSNMIPublicationTimestamp("other-publication.pdf", &nonSNMI)
	if !strings.HasPrefix(nonSNMI.FullText, value) || !strings.Contains(nonSNMI.HTML, value) {
		t.Fatal("timestamp was removed for a non-SNMI filename")
	}
}

func TestNativeSponsrTrailingPromotionCleanup(t *testing.T) {
	for _, example := range []struct {
		fixture, filename, articleExcerpt, teaserExcerpt string
		images                                           int
	}{
		{"sponsr-trailing-promotion/old-money-faq.pdf", "old-money-faq.pdf", "Вне периметра сегодняшнего текста", "Method to their Madness", 12},
		{"sponsr-trailing-promotion/crimsonanalytics.pdf", "crimsonanalytics.pdf", "Теперь последний из насущных вопросов", "коллапс американского рынка", 2},
	} {
		extracted := processMigrationFixture(t, example.fixture, example.filename)
		for name, content := range map[string]string{"full text": extracted.FullText, "HTML": extracted.HTML, "Markdown": extracted.Markdown} {
			if !strings.Contains(content, example.articleExcerpt) || strings.Contains(content, "Пропуск на новостной деск") ||
				strings.Contains(content, "Все самые свежие курсы по лучшей цене") || strings.Contains(content, example.teaserExcerpt) ||
				strings.Contains(content, "куплено на skladchik.ORG") {
				t.Errorf("%s trailing navigation or promotion cleanup failed for %s", name, example.fixture)
			}
		}
		if got := strings.Count(extracted.HTML, "<img"); got != example.images {
			t.Errorf("%s inline images = %d, want %d", example.fixture, got, example.images)
		}
	}
}
