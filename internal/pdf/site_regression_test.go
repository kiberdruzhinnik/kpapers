package pdf

import (
	"strings"
	"testing"
)

func TestFilenameDisplayTitleKeepsDateAndRemovesProviderSuffix(t *testing.T) {
	got := filenameDisplayTitle("2026-12-04 [skladchik.org].pdf")
	if got != "2026-12-04" {
		t.Fatalf("filenameDisplayTitle() = %q, want date without provider suffix", got)
	}
}

func TestSponsrTitleRepairRestoresTitleAndPreservesBodyBlocks(t *testing.T) {
	t.Run("restores title and removes publication metadata", func(t *testing.T) {
		var extracted ExtractedText
		extracted.FullText = "27 февр 11:44 58 минут Сразу к делу, коллеги."
		extracted.HTML = "<h1>27 февр 11:44 58 минут</h1>\n<h2>Сразу к делу, коллеги.</h2>"
		extracted.FirstPage = extracted.FullText
		repairSponsrTitleFromFilename("[Философское] «Старые деньги» — FAQ_ как правильно считать дивиденды [sklad.pdf", &extracted)
		wantHTML := "<h2><strong>[Философское] «Старые деньги» — FAQ: как правильно считать дивиденды</strong></h2>\n<p>Сразу к делу, коллеги.</p>"
		wantText := "[Философское] «Старые деньги» — FAQ: как правильно считать дивиденды\n\nСразу к делу, коллеги."
		if extracted.HTML != wantHTML || extracted.FirstPage != strings.ReplaceAll(wantText, "\n\n", "\n") || extracted.FullText != wantText || extracted.Markdown != "## **\\[Философское\\] «Старые деньги» — FAQ: как правильно считать дивиденды**\n\nСразу к делу, коллеги." {
			t.Fatalf("restored Sponsr output = %#v", extracted)
		}
	})

	t.Run("does not promote unrelated continuation", func(t *testing.T) {
		preview := "[Новостной деск] Новый импичмент Трампу"
		unrelated := "Подробности политической ситуации в Вашингтоне"
		var extracted ExtractedText
		extracted.FullText = preview + "\n\n" + unrelated + "\n\nТекст статьи."
		extracted.HTML = "<h2><strong>" + preview + "</strong></h2>\n<p>" + unrelated + "</p>\n<p>Текст статьи.</p>"
		extracted.FirstPage = preview + "\n" + unrelated
		repairSponsrTitleFromFilename("2026.11.30 197935 [Новостной деск] Новый импичмент Трампу [skladchik.org].pdf", &extracted)
		if !strings.HasPrefix(extracted.HTML, "<h2><strong>"+preview+"</strong></h2>") || !strings.Contains(extracted.HTML, "<p>"+unrelated+"</p>") || !strings.Contains(extracted.FullText, unrelated) || !strings.Contains(extracted.FirstPage, unrelated) {
			t.Fatalf("unrelated continuation was promoted or removed: %#v", extracted)
		}
	})

	t.Run("keeps body blocks, quote, and section heading", func(t *testing.T) {
		var extracted ExtractedText
		extracted.FullText = "27 февр 11:44 58 минут body"
		extracted.HTML = "<p>27 февр 11:44</p>\n<h1><strong>это не инвестиционные рекомендации</strong></h1>\n<h2>Сразу к делу, коллеги.</h2>\n<h2><strong>Раздел статьи</strong></h2>\n<blockquote><p>Традиционные технические предуведомления:</p></blockquote>\n<p>Обычный текст после цитаты.</p>"
		extracted.FirstPage = extracted.FullText
		repairSponsrTitleFromFilename("[Философское] «Старые деньги» — FAQ_ как правильно считать дивиденды.pdf", &extracted)
		for _, want := range []string{
			"<h2><strong>[Философское] «Старые деньги» — FAQ: как правильно считать дивиденды</strong></h2>",
			"<p><strong>это не инвестиционные рекомендации</strong></p>",
			"<p>Сразу к делу, коллеги.</p>",
			"<h2><strong>Раздел статьи</strong></h2>",
			"<blockquote><p>Традиционные технические предуведомления:</p></blockquote>",
			"<p>Обычный текст после цитаты.</p>",
		} {
			if !strings.Contains(extracted.HTML, want) {
				t.Fatalf("Sponsr repair lost %q: %s", want, extracted.HTML)
			}
		}
		if strings.Contains(extracted.HTML, "27 февр 11:44") || !strings.HasPrefix(extracted.Markdown, "## **\\[Философское\\]") || !strings.Contains(extracted.Markdown, "> Традиционные технические предуведомления:") {
			t.Fatalf("Sponsr repair changed publication blocks: %#v", extracted)
		}
	})
}

func TestCrimsonPreambleCleanupLeavesArticleTitleAndBody(t *testing.T) {
	pages := [][]StyledLine{{
		siteTestLine("Кримсон Аналитика –", 22, 0, 400),
		siteTestLine("CrimsonAnalytics", 22, 0, 380),
		siteTestLine("Кримсон Аналитика – CrimsonAnalytics", 12, 0, 360),
		siteTestLine("19 нояб 10:49", 10, 0, 340),
		siteTestLine("1 минута", 10, 0, 320),
		siteTestLine("[Новостной деск] Последствия ударов по Крымскому мосту", 22, 0, 280),
		siteTestLine("Сразу к делу, дорогие коллеги.", 12, 0, 240),
	}}
	extracted, err := finalizePagesWithImages(pages, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(extracted.FirstPage, "[Новостной деск] Последствия ударов") || strings.Contains(extracted.FirstPage, "Кримсон Аналитика") || strings.Contains(extracted.FirstPage, "19 нояб 10:49") || strings.Contains(extracted.FirstPage, "1 минута") {
		t.Fatalf("Crimson preamble remained or article title was removed: %#v", extracted)
	}
}

func TestNewsdeskCutoffRequiresCompleteDisclaimerAndPreservesArticle(t *testing.T) {
	for _, series := range []string{"Кофе с банкиром", "Пропуск на новостной деск"} {
		pages := [][]StyledLine{
			{
				siteTestLine("Article closing paragraph remains.", 12, 0, 200),
				siteTestLine("Данная информация не является инвестиционной рекомендацией.", 12, 0, 180),
				siteTestLine("Данный документ не является инвестиционной рекомендацией", 12, 0, 160),
				siteTestLine("Данный документ не является личной", 12, 0, 140),
				siteTestLine("инвестиционной рекомендацией", 12, 0, 120),
			},
			{siteTestLine(series, 20, 0, 100), siteTestLine("[Новостной деск] Апдейты по бумагам Русского списка", 14, 0, 80)},
			{siteTestLine("Продолжение карточки", 14, 0, 60), siteTestLine("05 нояб 15:53", 10, 0, 40)},
		}
		extracted, err := finalizePagesWithImages(pages, nil, 3)
		if err != nil {
			t.Fatal(err)
		}
		for _, content := range []string{extracted.FullText, extracted.HTML} {
			if !strings.Contains(content, "Article closing paragraph remains.") || !strings.Contains(content, "Данная информация не является") || !strings.Contains(content, "Данный документ не является личной инвестиционной рекомендацией") {
				t.Fatalf("article disclaimer was lost: %s", content)
			}
			for _, removed := range []string{series, "Апдейты по бумагам", "Продолжение карточки", "05 нояб 15:53"} {
				if strings.Contains(content, removed) {
					t.Fatalf("trailing Newsdesk navigation %q remained: %s", removed, content)
				}
			}
		}
	}
}

func TestNewsdeskCutoffPreservesNoMarkerAndArticleContinuation(t *testing.T) {
	withoutMarker, err := finalizePagesWithImages([][]StyledLine{{
		siteTestLine("Article body remains.", 12, 0, 100),
		siteTestLine("Related article navigation", 12, 0, 80),
	}}, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(withoutMarker.FullText, "Article body remains.") || !strings.Contains(withoutMarker.FullText, "Related article navigation") {
		t.Fatalf("content was cut without a disclaimer marker: %#v", withoutMarker)
	}

	continued, err := finalizePagesWithImages([][]StyledLine{
		{siteTestLine("Earlier article content.", 12, 0, 140)},
		{
			siteTestLine("Пропуск на новостной деск", 20, 0, 120),
			siteTestLine("[Кофе с банкиром] Teaser [Новостной деск] Teaser", 14, 0, 100),
			siteTestLine("The article continues with substantive prose.", 12, 0, 80),
			siteTestLine("21 февр 12:00", 10, 0, 60),
		},
	}, nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{continued.FullText, continued.HTML} {
		if !strings.Contains(content, "Пропуск на новостной деск") || !strings.Contains(content, "Teaser") || !strings.Contains(content, "The article continues with substantive prose.") {
			t.Fatalf("Newsdesk marker was cut despite continuing prose: %s", content)
		}
	}
}
