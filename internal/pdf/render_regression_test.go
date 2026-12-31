package pdf

import (
	"strings"
	"testing"
)

func TestMarkdownRendererConvertsBoldHeadingParagraphs(t *testing.T) {
	got := HTMLToMarkdown("<h2>Title</h2>\n<p><b>Deeper section</b></p>")
	want := "## Title\n\n**Deeper section**"
	if got != want {
		t.Fatalf("HTMLToMarkdown() = %q, want %q", got, want)
	}
}

func TestLinesToHTMLPreservesBoldWordMetadata(t *testing.T) {
	makeWord := func(text string, left float32, weight FontWeight) Word {
		chars := make([]TextChar, 0, len([]rune(text)))
		index := 0
		for _, character := range text {
			chars = append(chars, TextChar{
				Char:       character,
				BBox:       NewRect(left+float32(index)*6, 20, 6, 12),
				FontName:   "Fixture",
				FontSize:   12,
				FontWeight: weight,
			})
			index++
		}
		return WordFromChars(chars)
	}
	words := []Word{
		makeWord("Слово", 0, FontWeightNormal),
		makeWord("важно", 72, FontWeightBold),
		makeWord("здесь.", 186, FontWeightNormal),
	}
	lines := textLinesToStyledLines([]TextLine{TextLineFromWords(words)})
	if len(lines) != 1 || len(lines[0].Runs) != 5 || lines[0].Runs[1].Text != " " || lines[0].Runs[1].Bold || lines[0].Runs[2].Text != "важно" || !lines[0].Runs[2].Bold {
		t.Fatalf("word style runs = %#v", lines)
	}
	if got := LinesToHTML([][]StyledLine{lines}); got != "<p>Слово <strong>важно</strong> здесь.</p>" {
		t.Fatalf("LinesToHTML() = %q", got)
	}
}

func TestLinesToHTMLKeepsNestedItalicRunsAndParagraphBoundaries(t *testing.T) {
	page := []StyledLine{
		testStyledLine("Attribution text", 12, 50, 250, false, false),
		{Runs: []StyledRun{{Text: "«Техас — крупнейший ", Italic: true}}, Size: 12, GapBefore: 32, Left: 50, Right: 250},
		{Runs: []StyledRun{{Text: "красный", Bold: true, Italic: true}, {Text: " штат в стране.", Italic: true}}, Size: 12, GapBefore: 16, Left: 50, Right: 250},
		{Runs: []StyledRun{{Text: "Демократ Джеймс Таларико", Italic: true}}, Size: 12, GapBefore: 32, Left: 50, Right: 250},
	}
	want := "<p>Attribution text</p>\n<p><em>«Техас — крупнейший <strong>красный</strong> штат в стране.</em></p>\n<p><em>Демократ Джеймс Таларико</em></p>"
	if got := LinesToHTML([][]StyledLine{page}); got != want {
		t.Fatalf("LinesToHTML() = %q, want %q", got, want)
	}
}

func TestOpeningTitleContinuationAndLargeGapStayDistinct(t *testing.T) {
	t.Run("continuation and lead", func(t *testing.T) {
		first := testStyledLine("Рухнувшие империи объясняют, зачем нужен", 36, 50, 250, false, false)
		continuation := testStyledLine("Трамп", 36, 50, 250, true, false)
		continuation.GapBefore = 44
		lead := testStyledLine("Сегодня для нас нет ничего актуальней судеб.", 23, 50, 250, false, false)
		lead.GapBefore = 62
		got := LinesToHTML([][]StyledLine{{first, continuation, lead}})
		want := "<h2>Рухнувшие империи объясняют, зачем нужен <strong>Трамп</strong></h2>\n<p>Сегодня для нас нет ничего актуальней судеб.</p>"
		if got != want {
			t.Fatalf("LinesToHTML() = %q, want %q", got, want)
		}
	})

	t.Run("large gap", func(t *testing.T) {
		first := testStyledLine("Рухнувшие империи объясняют, зачем нужен", 36, 50, 250, false, false)
		separate := testStyledLine("Трамп", 36, 50, 250, true, false)
		separate.GapBefore = 70
		got := LinesToHTML([][]StyledLine{{
			first,
			separate,
			testStyledLine("Сегодня для нас нет ничего актуальней судеб.", 23, 50, 250, false, false),
			testStyledLine("Прекрасное утро, ув. друзья, чтобы спокойно порассуждать.", 23, 50, 250, false, false),
		}})
		if !strings.HasPrefix(got, "<h2>Рухнувшие империи объясняют, зачем нужен</h2>") || !strings.Contains(got, "<h3><strong>Трамп</strong></h3>") || !strings.Contains(got, "<p>Сегодня для нас нет ничего актуальней судеб.") {
			t.Fatalf("separate opening blocks = %s", got)
		}
	})
}

func TestWrappedBracketedTitleStopsAtDisclaimer(t *testing.T) {
	title := "[Новостной деск] Новый импичмент Трампу, дуализм позиции Путина, сколько и кому заплатили за «голову» Дженсена Хуанга, вендетта против Nvidia и конспирологические хроники гражданской войны внутри американской силовой элиты"
	page := []StyledLine{
		testStyledLine("[Новостной деск] Новый импичмент Трампу,", 22, 50, 250, true, false),
		testStyledLine("дуализм позиции Путина, сколько и кому заплатили за «голову»", 22, 50, 250, false, false),
		testStyledLine("Дженсена Хуанга, вендетта против Nvidia и конспирологические хроники", 22, 50, 250, false, true),
		testStyledLine("гражданской войны внутри американской силовой элиты", 22, 50, 250, false, false),
		testStyledLine(literalMarkdownDisclaimer, 14, 50, 250, true, false),
		testStyledLine("Сразу к делу, дорогие коллеги.", 12, 50, 250, false, false),
	}
	got := LinesToHTML([][]StyledLine{page})
	plain := stripHTMLTags(got)
	if strings.Count(plain, title) != 1 || strings.Count(got, "<h2>") != 1 || strings.Contains(got, "<h1>") || strings.Contains(got, "<h4>") {
		t.Fatalf("wrapped title was not normalized once: %s", got)
	}
	if !strings.Contains(got, "<p><strong>**это не инвестиционные рекомендации**</strong></p>") || !strings.Contains(got, "<p>Сразу к делу, дорогие коллеги.</p>") {
		t.Fatalf("disclaimer or lead merged into title: %s", got)
	}
}

func TestProminentProseAndLowercaseContinuationKeepParagraphSemantics(t *testing.T) {
	t.Run("prominent prose", func(t *testing.T) {
		prominent := testStyledLine("Здесь уместно вспомнить нашу собственную недавнюю историю, в ходе которой под занавес 90-х как бы из ниоткуда явился В. В. Путин, воспитанник специфической профессиональной школы.", 14, 50, 250, false, false)
		prominent.GapBefore = 36
		page := [][]StyledLine{{
			testStyledLine("Document title", 24, 50, 250, true, false),
			testStyledLine("Ordinary body text establishes the common font size.", 12, 50, 250, false, false),
			prominent,
			testStyledLine("More ordinary body text follows the prominent paragraph.", 12, 50, 250, false, false),
		}}
		got := LinesToHTML(page)
		if !strings.HasPrefix(got, "<h2><strong>Document title</strong></h2>") || !strings.Contains(got, "<p>Здесь уместно вспомнить") || strings.Contains(got, "<h2>Здесь уместно") {
			t.Fatalf("prominent prose changed heading semantics: %s", got)
		}
	})

	t.Run("lowercase continuation", func(t *testing.T) {
		previous := testStyledLine("Впрочем, главной новостью с международно-дипломатического фронта, за не имением лучших, нам представляется занятный призыв двух", 12, 50, 250, false, false)
		next := testStyledLine("прокиевских европейских руководителей к Киеву. Согласно France24:", 12, 50, 250, false, false)
		page := [][]StyledLine{{
			testStyledLine("Document title", 20, 50, 250, false, false),
			testStyledLine("Common body size one", 10, 50, 250, false, false),
			testStyledLine("Common body size two", 10, 50, 250, false, false),
			testStyledLine("Common body size three", 10, 50, 250, false, false),
			previous,
			next,
		}}
		got := LinesToHTML(page)
		boundary := "двух прокиевских европейских руководителей к Киеву. Согласно France24:"
		if !strings.Contains(got, boundary) {
			t.Fatalf("lowercase continuation was split: %s", got)
		}
		joined := previous.Text() + " " + next.Text()
		if !strings.Contains(normalizeText(pagesToText(page)), joined) {
			t.Fatalf("plain text continuation was split: %s", pagesToText(page))
		}
		if strings.Contains(got, "<h3>прокиевских") || strings.Contains(got, "<p><b>прокиевских") {
			t.Fatalf("lowercase continuation was promoted: %s", got)
		}
		if !lowercaseProseContinuation(previous, next) {
			t.Fatalf("lowercase continuation predicate rejected compatible lines: %#v %#v", previous, next)
		}
		separate := testStyledLine("продолжение отдельной мысли.", 12, 50, 250, false, false)
		separate.GapBefore = 30
		if got := LinesToHTML([][]StyledLine{{testStyledLine("Завершённое предложение.", 12, 50, 250, false, false), separate}}); got != "<p>Завершённое предложение.</p>\n<p>продолжение отдельной мысли.</p>" {
			t.Fatalf("real paragraph boundary was collapsed: %q", got)
		}
	})
}
