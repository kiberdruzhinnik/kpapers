package pdf

import (
	"strings"
	"testing"
)

type layoutFixtureWord struct {
	text   string
	gap    float32
	italic bool
}

func layoutFixtureLine(words ...layoutFixtureWord) TextLine {
	position := float32(0)
	result := make([]Word, 0, len(words))
	for index, fixture := range words {
		if index > 0 {
			position += fixture.gap
		}
		width := max(float32(runeCount(fixture.text))*5, 1)
		result = append(result, Word{
			Text:        fixture.text,
			BBox:        NewRect(position, 0, width, 12),
			AvgFontSize: 12,
			IsItalic:    fixture.italic,
		})
		position += width
	}
	return TextLineFromWords(result)
}

func TestLayoutReportedWordReconstructionKeepsSpacingAndStyle(t *testing.T) {
	line := layoutFixtureLine(
		layoutFixtureWord{text: "У"},
		layoutFixtureWord{text: "современной", gap: 4},
		layoutFixtureWord{text: "поп", gap: 4},
		layoutFixtureWord{text: "-"},
		layoutFixtureWord{text: "психологии"},
		layoutFixtureWord{text: "на", gap: 4},
		layoutFixtureWord{text: "эту", gap: 4},
		layoutFixtureWord{text: "тему", gap: 4},
		layoutFixtureWord{text: "имеется", gap: 4},
		layoutFixtureWord{text: "сколько", gap: 4},
		layoutFixtureWord{text: "угодно", gap: 4},
		layoutFixtureWord{text: "воркования", gap: 4},
		layoutFixtureWord{text: "вида", gap: 4},
		layoutFixtureWord{text: "«надо", gap: 4},
		layoutFixtureWord{text: "понять", gap: 4},
		layoutFixtureWord{text: "и", gap: 4},
		layoutFixtureWord{text: "учесть»,", gap: 4},
		layoutFixtureWord{text: "«инерция", gap: 4},
		layoutFixtureWord{text: "восприятия»,", gap: 4},
		layoutFixtureWord{text: "«привычка", gap: 4},
		layoutFixtureWord{text: "к", gap: 4},
		layoutFixtureWord{text: "прежнему", gap: 4},
		layoutFixtureWord{text: "распределению", gap: 4},
		layoutFixtureWord{text: "ролей", gap: 4},
		layoutFixtureWord{text: "спаситель", gap: 4, italic: true},
		layoutFixtureWord{text: "—", gap: 4, italic: true},
		layoutFixtureWord{text: "заколдованная", gap: 4, italic: true},
		layoutFixtureWord{text: "жертва", gap: 4, italic: true},
		layoutFixtureWord{text: "»", italic: true},
		layoutFixtureWord{text: "и", gap: 4},
		layoutFixtureWord{text: "всё", gap: 4},
		layoutFixtureWord{text: "такое.", gap: 4},
	)
	styled := textLinesToStyledLines([]TextLine{line})
	wantText := "У современной поп-психологии на эту тему имеется сколько угодно воркования вида «надо понять и учесть», «инерция восприятия», «привычка к прежнему распределению ролей спаситель — заколдованная жертва» и всё такое."
	if len(styled) != 1 || styled[0].Text() != wantText {
		t.Fatalf("reported word reconstruction = %#v", styled)
	}
	wantHTML := "<p>У современной поп-психологии на эту тему имеется сколько угодно воркования вида «надо понять и учесть», «инерция восприятия», «привычка к прежнему распределению ролей <em>спаситель — заколдованная жертва»</em> и всё такое.</p>"
	if got := LinesToHTML([][]StyledLine{styled}); got != wantHTML {
		t.Fatalf("reported word HTML = %q, want %q", got, wantHTML)
	}
}

func TestLayoutPageContinuationGoldenOutputCases(t *testing.T) {
	cases := []struct {
		name       string
		previous   string
		next       string
		want       string
		paragraphs bool
	}{
		{
			name:     "conditional uppercase continuation",
			previous: "Он пригрозил ударом, если",
			next:     "Гавана предпримет ответные меры.",
			want:     "Он пригрозил ударом, если Гавана предпримет ответные меры.",
		},
		{
			name:     "em dash continuation",
			previous: "Копить деньги и бриться",
			next:     "— вещи в равной степени необходимые",
			want:     "Копить деньги и бриться — вещи в равной степени необходимые",
		},
		{
			name:     "abbreviation continuation",
			previous: "Также почти 70% этих ув.",
			next:     "россиян приобрели по три игры",
			want:     "Также почти 70% этих ув. россиян приобрели по три игры",
		},
		{
			name:     "proper name continuation",
			previous: "Как мы знаем из фильма, Гай Юлий Цезарь",
			next:     "Август Германик пришёл к власти.",
			want:     "Как мы знаем из фильма, Гай Юлий Цезарь Август Германик пришёл к власти.",
		},
		{
			name:     "parenthetical continuation",
			previous: "Это не служение, а самообслуживание — и на практике",
			next:     "(просто напоминаю статистику) далее растут тревоги.",
			want:     "Это не служение, а самообслуживание — и на практике (просто напоминаю статистику) далее растут тревоги.",
		},
		{
			name:     "quoted continuation",
			previous: "В практическом смысле в элитном сознании не могут одновременно",
			next:     "«гореть» несколько тем. Всегда главные конфликты.",
			want:     "В практическом смысле в элитном сознании не могут одновременно «гореть» несколько тем. Всегда главные конфликты.",
		},
		{
			name:       "new quote after completed sentence",
			previous:   "Предыдущий абзац полностью завершён.",
			next:       "«Это новая тема.»",
			want:       "Предыдущий абзац полностью завершён.\n\n«Это новая тема.»",
			paragraphs: true,
		},
		{
			name:       "new em dash paragraph after completed sentence",
			previous:   "Предыдущий абзац полностью завершён.",
			next:       "— Это новая мысль.",
			want:       "Предыдущий абзац полностью завершён.\n\n— Это новая мысль.",
			paragraphs: true,
		},
		{
			name:       "new paragraph after completed link",
			previous:   "Предыдущий апдейт тут -> sponsr.ru/crimsonanalytics/172225",
			next:       "Традиционно напоминаю несколько моментов:",
			want:       "Предыдущий апдейт тут -> sponsr.ru/crimsonanalytics/172225\n\nТрадиционно напоминаю несколько моментов:",
			paragraphs: true,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			pages := [][]StyledLine{{testStyledLine(test.previous, 12, 50, 450, false, false)}, {testStyledLine(test.next, 12, 50, 450, false, false)}}
			if got := normalizeText(pagesToText(pages)); got != test.want {
				t.Errorf("pagesToText() = %q, want %q", got, test.want)
			}
			htmlParts := []string{test.want}
			if test.paragraphs {
				htmlParts = strings.Split(test.want, "\n\n")
			}
			for index := range htmlParts {
				htmlParts[index] = strings.ReplaceAll(htmlParts[index], "->", "-&gt;")
				htmlParts[index] = "<p>" + htmlParts[index] + "</p>"
			}
			wantHTML := strings.Join(htmlParts, "\n")
			if got := LinesToHTML(pages); got != wantHTML {
				t.Errorf("LinesToHTML() = %q, want %q", got, wantHTML)
			}
		})
	}
}

func TestLayoutQuoteRenderingAcrossPageBreaksAndNoticeBlocks(t *testing.T) {
	t.Run("quote continuation with shifted indent", func(t *testing.T) {
		bodyBefore := testStyledLine("Ordinary text before the quote.", 12, 50, 300, false, false)
		bodyBefore.Y = 400
		quoteBefore := testStyledLine("Quoted passage begins,", 12, 60, 300, false, false)
		quoteBefore.Y = 300
		quoteBefore.QuoteMember = true
		quoteAfter := testStyledLine("continues on the next page.", 12, 54, 300, false, false)
		quoteAfter.Y = 400
		quoteAfter.QuoteMember = true
		bodyAfter := testStyledLine("Ordinary text after the quote.", 12, 50, 300, false, false)
		bodyAfter.Y = 300
		got := LinesToHTML([][]StyledLine{{bodyBefore, quoteBefore}, {quoteAfter, bodyAfter}})
		if !strings.Contains(got, "<blockquote><p>Quoted passage begins, continues on the next page.</p></blockquote>") {
			t.Fatalf("page-spanning quote was not joined: %s", got)
		}
		if !strings.Contains(got, "</blockquote>\n<p>Ordinary text after the quote.</p>") {
			t.Fatalf("page-spanning quote did not close at body text: %s", got)
		}
	})

	t.Run("page quote continuation survives a missing rule marker", func(t *testing.T) {
		quoteBefore := testStyledLine("Quoted passage begins,", 12, 60, 300, false, false)
		quoteBefore.Y = 300
		quoteBefore.QuoteMember = true
		quoteAfter := testStyledLine("continues on the next page.", 12, 60, 300, false, false)
		quoteAfter.Y = 400
		bodyAfter := testStyledLine("Ordinary text after the quote.", 12, 50, 300, false, false)
		bodyAfter.Y = 300
		got := LinesToHTML([][]StyledLine{{quoteBefore}, {quoteAfter, bodyAfter}})
		if !strings.Contains(got, "<blockquote><p>Quoted passage begins, continues on the next page.</p></blockquote>") {
			t.Fatalf("page quote continuation lost quote styling: %s", got)
		}
		if !strings.Contains(got, "</blockquote>\n<p>Ordinary text after the quote.</p>") {
			t.Fatalf("page quote continuation swallowed following prose: %s", got)
		}
	})

	t.Run("source-marked quote continues with a shifted indent", func(t *testing.T) {
		start := testStyledLine("Поддержав рост", 12, 50, 250, false, false)
		start.Y = 100
		start.QuoteMember = true
		continued := testStyledLine("до 5600 долларов за унцию к концу 2028 года (рис. 1).", 12, 70, 350, false, false)
		continued.Y = 400
		continued.QuoteMember = true
		bodyAfter := testStyledLine("Выводы — самостоятельно.", 12, 50, 250, false, false)
		bodyAfter.Y = 300
		got := LinesToHTML([][]StyledLine{{start}, {continued, bodyAfter}})
		if !strings.Contains(got, "<blockquote><p>Поддержав рост до 5600 долларов за унцию к концу 2028 года (рис. 1).</p></blockquote>") {
			t.Fatalf("quote did not include its unindented opening line: %s", got)
		}
		if !strings.Contains(got, "</blockquote>\n<p>Выводы — самостоятельно.</p>") {
			t.Fatalf("quote did not close at body text: %s", got)
		}
	})

	t.Run("ordinary indented lines stay in the paragraph", func(t *testing.T) {
		start := testStyledLine("В современном виде", 12, 50, 180, false, false)
		indented := testStyledLine("компания на бирже с 2008 года", 12, 70, 300, false, false)
		continued := testStyledLine("берём цену примерно $4,00.", 12, 50, 250, false, false)
		got := LinesToHTML([][]StyledLine{{start, indented, continued}})
		want := "<p>В современном виде компания на бирже с 2008 года берём цену примерно $4,00.</p>"
		if got != want {
			t.Fatalf("ordinary indented paragraph = %q, want %q", got, want)
		}
	})

	t.Run("technical notice stays in one blockquote", func(t *testing.T) {
		notice := testStyledLine("Традиционные технические предуведомления:", 12, 70, 380, false, false)
		continuation := testStyledLine("Для новых читателей: начинайте с этого текста.", 12, 70, 380, false, false)
		continuation.GapBefore = 32
		following := testStyledLine("Обычный текст после предуведомления.", 12, 50, 350, false, false)
		following.GapBefore = 32
		got := LinesToHTML([][]StyledLine{{testStyledLine("Начало статьи.", 12, 50, 140, false, false), notice, continuation, following}})
		want := "<p>Начало статьи.</p>\n<blockquote><p>Традиционные технические предуведомления:</p>\n<p>Для новых читателей: начинайте с этого текста.</p></blockquote>\n<p>Обычный текст после предуведомления.</p>"
		if got != want {
			t.Fatalf("technical notice blocks = %q, want %q", got, want)
		}
	})
}

func TestLayoutFullWidthPageContinuationRendersTextHTMLAndMarkdown(t *testing.T) {
	positioned := func(text string, right float32) StyledLine {
		line := testStyledLine(text, 12, 85, right, false, false)
		line.GapBefore = 18
		return line
	}
	context := func() []StyledLine {
		lines := make([]StyledLine, 0, 10)
		for index := 0; index < 10; index++ {
			lines = append(lines, positioned("Обычная строка основного текста продолжает повествование", 545+float32(index%4)))
		}
		return lines
	}

	positive := context()
	positive = append(positive, positioned("государствах, все их рано или поздно поглотило вечное проклятие", 508))
	positivePages := [][]StyledLine{positive, {
		positioned("Востока — вечная варварская угроза и вечный ответ на неё в виде", 504),
		positioned("рабства и деспотизма.", 227),
	}}
	joined := "поглотило вечное проклятие Востока — вечная варварская угроза и вечный ответ на неё в виде рабства и деспотизма."
	if text := normalizeText(pagesToText(positivePages)); !strings.Contains(text, joined) {
		t.Fatalf("full-width text continuation was split: %s", text)
	}
	html := LinesToHTML(positivePages)
	if !strings.Contains(html, joined) || strings.Contains(html, "проклятие</p>") {
		t.Fatalf("full-width HTML continuation was split: %s", html)
	}
	markdown := HTMLToMarkdown(html)
	if !strings.Contains(markdown, joined) {
		t.Fatalf("full-width Markdown continuation was split: %s", markdown)
	}

	negative := context()
	negative = append(negative, positioned("3. Ему нравился вкус колы", 227))
	negativePages := [][]StyledLine{negative, {
		positioned("Даже в периоды экономических сложностей, Монро докупал акции.", 450),
		positioned("Ставка себя оправдала.", 200),
	}}
	if text := normalizeText(pagesToText(negativePages)); !strings.Contains(text, "вкус колы\n\nДаже в периоды") {
		t.Fatalf("short line was joined across pages: %s", text)
	}
	if html := LinesToHTML(negativePages); !strings.Contains(html, "колы</p>\n<p>Даже в периоды") {
		t.Fatalf("short line paragraph boundary was lost: %s", html)
	}
}

func TestLayoutHyphenCasesAcrossLineAndPageBreaks(t *testing.T) {
	if err := InitializeHunspell(); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		left, right, want string
	}{
		{"пристрасти-", "лись", "пристрастились"},
		{"достопримечатель-", "ностями", "достопримечательностями"},
		{"во-", "вторых", "во-вторых"},
		{"по-", "товарищески", "по-товарищески"},
		{"frozen-", "thawed", "frozen-thawed"},
		{"PDF-", "файл", "PDF-файл"},
	} {
		t.Run(test.left+test.right, func(t *testing.T) {
			first := testStyledLine(test.left, 12, 50, 250, false, false)
			second := testStyledLine(test.right, 12, 50, 250, false, false)
			for _, pages := range [][][]StyledLine{{{first, second}}, {{first}, {second}}} {
				if got := pagesToText(pages); got != test.want {
					t.Errorf("pagesToText() = %q, want %q", got, test.want)
				}
				if got := LinesToHTML(pages); got != "<p>"+test.want+"</p>" {
					t.Errorf("LinesToHTML() = %q, want %q", got, "<p>"+test.want+"</p>")
				}
			}
		})
	}
}
