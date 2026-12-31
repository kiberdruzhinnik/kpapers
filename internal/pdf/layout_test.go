package pdf

import (
	"strings"
	"testing"
)

func TestTextLinesToStyledLinesRestoresSpanStylesAndFallback(t *testing.T) {
	word := WordFromChars([]TextChar{
		{Char: 'A', BBox: NewRect(10, 40, 6, 12), FontSize: 12, FontWeight: FontWeightBold, Sequence: 1},
		{Char: 'b', BBox: NewRect(16, 40, 6, 10), FontSize: 10, FontWeight: FontWeightNormal, Sequence: 2},
		{Char: 'C', BBox: NewRect(22, 40, 6, 12), FontSize: 12, FontWeight: FontWeightBold, IsItalic: true, Sequence: 3},
	})
	fallback := Word{Text: "replacement", BBox: NewRect(10, 20, 70, 12), AvgFontSize: 12, IsBold: true}
	lines := textLinesToStyledLines([]TextLine{TextLineFromWords([]Word{word}), TextLineFromWords([]Word{fallback})})
	if len(lines) != 2 || lines[0].Text() != "AbC" || lines[0].Size != 12 {
		t.Fatalf("styled lines = %#v", lines)
	}
	if len(lines[0].Runs) != 3 || !lines[0].Runs[0].Bold || lines[0].Runs[1].Bold || !lines[0].Runs[2].Bold || !lines[0].Runs[2].Italic {
		t.Fatalf("style chunks = %#v", lines[0].Runs)
	}
	if lines[1].Text() != "replacement" || !lines[1].Runs[0].Bold {
		t.Fatalf("fallback run = %#v", lines[1].Runs)
	}
}

func TestMergedWordRestoresStylesSizeSpacingAndFallsBackForStaleCharacters(t *testing.T) {
	characters := []TextChar{
		{Char: 'A', BBox: NewRect(0, 0, 5, 12), FontSize: 12, FontWeight: FontWeightBold},
		{Char: 'b', BBox: NewRect(8, 0, 5, 10), FontSize: 10, FontWeight: FontWeightNormal},
		{Char: 'C', BBox: NewRect(13, 0, 5, 12), FontSize: 12, FontWeight: FontWeightBold, IsItalic: true},
	}
	styled := WordFromChars(characters)
	fallback := styled
	fallback.Text = "replacement"
	fallback.IsBold = true
	lines := textLinesToStyledLines([]TextLine{
		TextLineFromWords([]Word{styled}),
		TextLineFromWords([]Word{fallback}),
	})
	if len(lines) != 2 || lines[0].Text() != "A bC" || lines[0].Size != 12 {
		t.Fatalf("styled merged word = %#v", lines)
	}
	if len(lines[0].Runs) != 4 || !lines[0].Runs[0].Bold || lines[0].Runs[1].Text != " " || lines[0].Runs[2].Bold || !lines[0].Runs[3].Bold || !lines[0].Runs[3].Italic {
		t.Fatalf("styled word runs = %#v", lines[0].Runs)
	}
	if lines[1].Text() != "replacement" || !lines[1].Runs[0].Bold {
		t.Fatalf("stale character fallback = %#v", lines[1])
	}
}

func TestTextLinesToStyledLinesRestoresSpaceInsideMergedNativeWord(t *testing.T) {
	characters := []TextChar{
		{Char: 'f', BBox: NewRect(0, 0, 5, 12), FontSize: 12, Sequence: 1},
		{Char: 'o', BBox: NewRect(5, 0, 5, 12), FontSize: 12, Sequence: 1},
		{Char: 'o', BBox: NewRect(10, 0, 5, 12), FontSize: 12, Sequence: 1},
		{Char: '/', BBox: NewRect(20, 0, 3, 12), FontSize: 12, Sequence: 1},
		{Char: 'b', BBox: NewRect(23, 0, 5, 12), FontSize: 12, Sequence: 1},
		{Char: 'a', BBox: NewRect(28, 0, 5, 12), FontSize: 12, Sequence: 1},
		{Char: 'r', BBox: NewRect(33, 0, 5, 12), FontSize: 12, Sequence: 1},
	}
	line := TextLineFromWords([]Word{WordFromChars(characters)})
	if got, want := textLinesToStyledLines([]TextLine{line})[0].Text(), "foo /bar"; got != want {
		t.Fatalf("merged native word text = %q, want %q", got, want)
	}
}

func TestWordSeparatorUsesGeometryTextAndScriptBoundaries(t *testing.T) {
	for _, test := range []struct {
		previous, next string
		gap            float32
		want           bool
	}{
		{"два", "слова", 3, true},
		{"слово", ",", 8, false},
		{"по", "-", 8, false},
		{"по-", "идиотски", 8, false},
		{"два", "(слова", 0, true},
		{"слово", "«цитата", 0, true},
		{"PDF", "файл", 0, false},
		{"строка", "12", 0, false},
		{"12", "лет", 0, false},
		{"слово", "следующее", 1, false},
		{"элите", "(если", 0, true},
		{"руководства", "(возможно)", 0, true},
	} {
		if got := shouldInsertWordSpace(test.previous, test.next, test.gap, 12); got != test.want {
			t.Errorf("shouldInsertWordSpace(%q, %q, %v) = %t, want %t", test.previous, test.next, test.gap, got, test.want)
		}
	}
	for _, test := range []struct{ previous, next string }{
		{"PDF", "файл"},
		{"строка", "12"},
		{"12", "лет"},
	} {
		if !wordBoundaryRequiresSpace(test.previous, test.next) {
			t.Errorf("native word boundary %q + %q did not require a space", test.previous, test.next)
		}
	}
	line := TextLineFromWords([]Word{
		{Text: "два", BBox: NewRect(0, 0, 15, 12), AvgFontSize: 12},
		{Text: "слова", BBox: NewRect(18, 0, 25, 12), AvgFontSize: 12},
		{Text: ",", BBox: NewRect(43, 0, 3, 12), AvgFontSize: 12},
	})
	if got := textLinesToStyledLines([]TextLine{line})[0].Text(); got != "два слова," {
		t.Fatalf("word separator output = %q", got)
	}
}

func TestTextLinesToStyledLinesKeepsMixedScriptWordTogether(t *testing.T) {
	chars := []TextChar{
		{Char: 'R', BBox: NewRect(10, 20, 6, 12), FontSize: 12, Sequence: 1},
		{Char: 'а', BBox: NewRect(16, 20, 6, 12), FontSize: 12, Sequence: 2},
		{Char: 'p', BBox: NewRect(22, 20, 6, 12), FontSize: 12, Sequence: 3},
		{Char: 'p', BBox: NewRect(28, 20, 6, 12), FontSize: 12, Sequence: 3},
		{Char: 'o', BBox: NewRect(34, 20, 6, 12), FontSize: 12, Sequence: 3},
		{Char: 'r', BBox: NewRect(40, 20, 6, 12), FontSize: 12, Sequence: 3},
		{Char: 't', BBox: NewRect(46, 20, 6, 12), FontSize: 12, Sequence: 3},
		{Char: 'e', BBox: NewRect(52, 20, 6, 12), FontSize: 12, Sequence: 3},
		{Char: 'u', BBox: NewRect(58, 20, 6, 12), FontSize: 12, Sequence: 3},
		{Char: 'r', BBox: NewRect(64, 20, 6, 12), FontSize: 12, Sequence: 3},
	}
	line := TextLineFromWords([]Word{WordFromChars(chars)})
	if got := textLinesToStyledLines([]TextLine{line})[0].Text(); got != "Rаpporteur" {
		t.Fatalf("mixed-script name = %q, want %q", got, "Rаpporteur")
	}
}

func TestWordSeparatorKeepsLatinLetterDigitIdentifiersTogether(t *testing.T) {
	for _, test := range []struct{ previous, next string }{
		{"G", "7"},
		{"G", "20"},
		{"www", "2.deloitte"},
		{"c", "1"},
		{"1", "heZDrV"},
		{"heZDrV", "39"},
		{"39", "U"},
	} {
		if shouldInsertWordSpace(test.previous, test.next, 0, 12) || wordBoundaryRequiresSpace(test.previous, test.next) {
			t.Errorf("compact Latin identifier %q + %q was split", test.previous, test.next)
		}
	}
	line := TextLineFromWords([]Word{
		{Text: "G", BBox: NewRect(10, 20, 6, 12), AvgFontSize: 12},
		{Text: "7", BBox: NewRect(16, 20, 6, 12), AvgFontSize: 12},
	})
	if got := textLinesToStyledLines([]TextLine{line})[0].Text(); got != "G7" {
		t.Fatalf("compact Latin identifier = %q, want %q", got, "G7")
	}
}

func TestTextLinesToStyledLinesPreservesNativeWordBoundariesWithTouchingBoxes(t *testing.T) {
	line := TextLineFromWords([]Word{
		{Text: "Традиционные", BBox: NewRect(10, 20, 50, 12), AvgFontSize: 12},
		{Text: "технические", BBox: NewRect(60, 20, 50, 12), AvgFontSize: 12},
		{Text: ":", BBox: NewRect(110, 20, 3, 12), AvgFontSize: 12},
	})
	styled := textLinesToStyledLines([]TextLine{line})
	if len(styled) != 1 || styled[0].Text() != "Традиционные технические:" {
		t.Fatalf("styled line = %#v", styled)
	}
}

func TestRejoinSplitDecimalsRequiresClearUnlinkedGap(t *testing.T) {
	left := decimalTestWord("12", 0, 10, 10)
	right := decimalTestWord("34", 16, 10, 10)
	lines := []TextLine{TextLineFromWords([]Word{left, right})}
	rejoinSplitDecimals(lines, func(box Rect) bool { return box.X == 16 })
	line := lines[0]
	if got := line.Text; got != "12 34" {
		t.Fatalf("linked decimal = %q", got)
	}
	lines = []TextLine{line}
	rejoinSplitDecimals(lines, func(Rect) bool { return false })
	line = lines[0]
	if line.Text != "12.34" || charsText(line.Words[0].Chars) != line.Words[0].Text {
		t.Fatalf("joined decimal = %#v", line)
	}
	for _, blocked := range [][]Word{
		{decimalTestWord("12", 0, 10, 10), decimalTestWord("34", 25, 10, 10)},
		{decimalTestWord("12", 0, 10, 10), decimalTestWord("34", 16, 8, 8)},
		{decimalTestWord("12", 0, 10, 10), decimalTestWord("ab", 16, 10, 10)},
		{decimalTestWord("12", 0, 10, 10), decimalTestWord("34", 16, 10, 10), decimalTestWord("x", 11, 10, 10)},
	} {
		candidate := TextLineFromWords(blocked)
		before := candidate.Text
		candidates := []TextLine{candidate}
		rejoinSplitDecimals(candidates, func(Rect) bool { return false })
		if candidates[0].Text != before {
			t.Errorf("blocked decimal changed %q to %q", before, candidates[0].Text)
		}
	}
}

func TestBodyRightEdgeUsesNinetiethPercentileOfWideBodyLines(t *testing.T) {
	if _, ok := bodyRightEdge(nil, 12); ok {
		t.Fatal("sparse page returned a body edge")
	}
	lines := make([]StyledLine, 0, 11)
	for index := 0; index < 10; index++ {
		lines = append(lines, testStyledLine("Full width body line", 12, 60, 540, false, false))
	}
	lines = append(lines, testStyledLine("Outlier", 12, 60, 620, false, false))
	if edge, ok := bodyRightEdge([][]StyledLine{lines}, 12); !ok || edge != 540 {
		t.Fatalf("body right edge = %v, %t", edge, ok)
	}
	if _, ok := bodyRightEdge([][]StyledLine{lines[:7]}, 12); ok {
		t.Fatal("seven lines were enough to estimate body edge")
	}
}

func TestBodyRightEdgeRejectsSparseAndNarrowPages(t *testing.T) {
	if _, ok := bodyRightEdge([][]StyledLine{{}, {}}, 12); ok {
		t.Fatal("empty pages returned a body edge")
	}
	narrow := make([]StyledLine, 12)
	for index := range narrow {
		narrow[index] = testStyledLine("123", 12, 300, 320, false, false)
	}
	if _, ok := bodyRightEdge([][]StyledLine{narrow}, 12); ok {
		t.Fatal("narrow page labels defined the body edge")
	}
	sevenWide := make([]StyledLine, 7)
	for index := range sevenWide {
		sevenWide[index] = testStyledLine("Full width body line", 12, 60, 548, false, false)
	}
	if _, ok := bodyRightEdge([][]StyledLine{sevenWide}, 12); ok {
		t.Fatal("seven body lines were enough to define the body edge")
	}
}

func TestBodyTextSizeAndHeadingCandidatesUseSizeStyleAndIsolation(t *testing.T) {
	if got := bodyTextSize([][]StyledLine{{
		testStyledLine("Body one", 12, 50, 250, false, false),
		testStyledLine("Body two", 12, 50, 250, false, false),
		testStyledLine("Large title", 22, 50, 250, true, false),
	}}); got != 12 {
		t.Fatalf("body text size = %v", got)
	}
	if !isHeadingCandidate(testStyledLine("Bold heading", 13, 50, 250, true, false), 12) {
		t.Fatal("slightly larger bold line was not recognized as a heading")
	}
	if !isHeadingCandidate(testStyledLine("Short label:", 13, 50, 250, false, false), 12) {
		t.Fatal("short colon heading was not recognized")
	}
	if !isHeadingCandidate(StyledLine{Runs: []StyledRun{{Text: "Isolated title"}}, Size: 17, GapBefore: 20}, 12) {
		t.Fatal("large isolated line was not recognized as a heading")
	}
	if isHeadingCandidate(testStyledLine("Ordinary body", 12, 50, 250, false, false), 12) {
		t.Fatal("ordinary body line was treated as a heading")
	}
}

func TestPageBoundaryContinuationUsesTextLayoutAndStyle(t *testing.T) {
	previous := testStyledLine("... государствах, все их поглотило проклятие", 12, 85, 508, false, false)
	next := testStyledLine("Востока — вечная варварская угроза", 12, 85, 500, false, false)
	bodyRight := float32(550)
	if !pageBoundaryContinues(previous, next, 12, &bodyRight) {
		t.Fatal("full-width uppercase continuation was rejected")
	}
	if pageBoundaryContinues(previous, next, 12, nil) {
		t.Fatal("uppercase continuation joined without measured body width")
	}
	short := testStyledLine("Первый абзац закончился.", 12, 85, 508, false, false)
	if pageBoundaryContinues(short, next, 12, &bodyRight) {
		t.Fatal("completed sentence continued")
	}
	lower := testStyledLine("и продолжение текста", 12, 85, 450, false, false)
	comma := testStyledLine("Предыдущая часть заканчивается запятой,", 12, 85, 490, false, false)
	if !pageBoundaryContinues(comma, lower, 12, nil) {
		t.Fatal("lowercase prose continuation was rejected")
	}
	next.Size = 14
	if pageBoundaryContinues(previous, next, 12, &bodyRight) {
		t.Fatal("incompatible font size continued")
	}
}

func TestPageBoundaryContinuationGoldenCases(t *testing.T) {
	bodyRight := float32(550)
	for _, test := range []struct {
		name           string
		previous, next string
		bodyWidth      *float32
		want           bool
	}{
		{"unfinished conditional clause", "Он пригрозил ударом, если", "Гавана предпримет ответные меры.", nil, true},
		{"em dash continuation", "Копить деньги и бриться", "— вещи в равной степени необходимые", nil, true},
		{"abbreviation", "Также почти 70% этих ув.", "россиян приобрели по три игры", nil, true},
		{"honorific before uppercase", "В первую очередь стоит отметить ценность тезиса ув.", "Собеседника. Идея продолжает прежнюю мысль.", nil, true},
		{"proper name sequence", "В музыке особенно известен Иоганн Себастьян", "Бах, родившийся в Германии.", nil, true},
		{"proper name across multiple parts", "Как мы знаем из фильма, Гай Юлий Цезарь", "Август Германик пришёл к власти.", nil, true},
		{"abbreviation t d", "Можно использовать другие способы, т. д.", "если они продолжают ту же мысль.", nil, true},
		{"abbreviation t p", "Другой вариант, т. п.", "если он продолжает прежнюю мысль.", nil, true},
		{"abbreviation t e", "Приведён пример, т. е.", "если пояснение относится к нему.", nil, true},
		{"unclosed guillemet", "В тексте осталось «незавершённое", "Продолжение цитаты здесь.", nil, true},
		{"unclosed parenthesis", "Рассмотрим этот вариант (и ещё", "Другие варианты тоже подойдут.", nil, true},
		{"conditional uppercase clause", "Он пригрозил ударом, если", "Гавана предпримет ответные меры.", nil, true},
		{"full width uppercase", "... государствах, все их поглотило проклятие", "Востока — вечная варварская угроза", &bodyRight, true},
		{"finished sentence", "Первый абзац полностью завершен.", "Следующий абзац начинается здесь.", nil, false},
		{"indented next line", "... поглотило вечное проклятие", "Востока — вечная варварская угроза", &bodyRight, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			previous := testStyledLine(test.previous, 12, 85, 508, false, false)
			next := testStyledLine(test.next, 12, 85, 508, false, false)
			if test.name == "indented next line" {
				next.Left += 12
			}
			if got := pageBoundaryContinues(previous, next, 12, test.bodyWidth); got != test.want {
				t.Errorf("pageBoundaryContinues() = %t, want %t", got, test.want)
			}
		})
	}

	previous := testStyledLine("A matching sentence continues,", 12, 85, 508, false, false)
	next := testStyledLine("and then changes style", 12, 85, 508, true, false)
	if pageBoundaryContinues(previous, next, 12, nil) {
		t.Fatal("style mismatch was accepted as a page continuation")
	}
}

func TestPageBoundaryContinuationReportedUppercaseCases(t *testing.T) {
	bodyRight := float32(550)
	cases := [][2]string{
		{"... посадить некоторых и напугать многих представителей группы", "Вэнса, Тиля, Маска и всех остальных прагматиков."},
		{"... случае реализации действий в адрес Пекина (Москвы,", "Тегерана и далее нужно понимать последствия."},
		{"... ибо если вы помогаете Его", "Превосходительству Генерал-Адмиралу."},
		{"... самое безопасное место для форсирования", "Мары (это участок на границе Кении и Танзании)."},
		{"... послания покойного", "Баффетта акционерам и уроки китайского."},
		{"... упомянутом ув. Петром", "Риме. Речь об Акта Диурна."},
	}
	for _, pair := range cases {
		previous := testStyledLine(pair[0], 12, 85, 508, false, false)
		next := testStyledLine(pair[1], 12, 85, 500, false, false)
		if !pageBoundaryContinues(previous, next, 12, &bodyRight) {
			t.Errorf("reported uppercase continuation rejected: %q / %q", pair[0], pair[1])
		}
	}
}

func TestPageBoundaryContinuationRejectsUnrelatedCapitalizedParagraphs(t *testing.T) {
	cases := []struct {
		name           string
		previous, next string
		shiftNext      float32
		want           bool
	}{
		{"completed period before uppercase", "Первый абзац завершён.", "Следующая мысль начинается здесь.", 0, false},
		{"completed sentence before em dash", "Первый абзац завершён.", "— новая мысль.", 0, false},
		{"completed sentence before quoted paragraph", "Первый абзац завершён.", "«Новая мысль» начинается здесь.", 0, false},
		{"finished link before uppercase paragraph", "... апдейт тут -> sponsr.ru/crimsonanalytics/172225", "Традиционно напоминаю несколько моментов:", 0, false},
		{"capitalized word with incompatible indentation", "Предыдущий рассказчик упомянул Пушкин", "Но началась новая тема.", 12, false},
		{"parenthetical continuation", "Это не служение, а самообслуживание — и на практике", "(просто напоминаю статистику) далее растут тревоги.", 0, true},
		{"uppercase continuation inside an open quote", "Автор имеет погоняло", "«Сверчок» по причине своей говорливости.", 0, true},
		{"uppercase continuation inside parentheses", "Рассмотрим этот вариант (и ещё", "Другие варианты тоже подойдут.", 0, true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			previous := testStyledLine(test.previous, 12, 50, 250, false, false)
			next := testStyledLine(test.next, 12, 50+test.shiftNext, 250, false, false)
			if got := pageBoundaryContinues(previous, next, 12, nil); got != test.want {
				t.Errorf("pageBoundaryContinues() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestPageBoundaryQuoteContinuationAllowsIndentChange(t *testing.T) {
	previous := testStyledLine("Quoted passage begins,", 12, 60, 300, false, false)
	next := testStyledLine("continues on the next page.", 12, 42, 280, false, false)
	if pageBoundaryContinues(previous, next, 12, nil) {
		t.Fatal("ordinary continuation ignored incompatible indentation")
	}
	if !pageBoundaryQuoteContinues(previous, next, 12, nil) {
		t.Fatal("quoted continuation rejected a normal quote indentation change")
	}
}

func TestPageBoundaryContinuationAcceptsEmphasisOnFirstWord(t *testing.T) {
	previous := testStyledLine("уже отвечалось, потому что", 15, 50, 250, false, false)
	next := StyledLine{
		Runs: []StyledRun{
			{Text: "любой", Italic: true},
			{Text: " вопрос есть вопрос добра и зла."},
		},
		Size:  15,
		Left:  50,
		Right: 300,
	}
	if !pageBoundaryContinues(previous, next, 15, nil) {
		t.Fatal("page continuation rejected a matching style later in the next line")
	}
}

func TestPageContinuationTextPredicatesMatchBaselineEdgeCases(t *testing.T) {
	for _, test := range []struct {
		previous, next string
		want           bool
	}{
		{"Также почти 70% этих ув.", "россиян приобрели по три игры", true},
		{"Можно использовать и другие способы, т. д.", "если они продолжают ту же мысль", true},
		{"Можно использовать другой вариант, т. п.", "если он продолжает ту же мысль", true},
		{"Приведён пример, т. е.", "если пояснение относится к нему", true},
		{"Составное слово содержитнеув.", "Продолжение начинается здесь", false},
	} {
		if got := abbreviationContinues(test.previous, test.next); got != test.want {
			t.Errorf("abbreviationContinues(%q, %q) = %t, want %t", test.previous, test.next, got, test.want)
		}
	}
	for _, test := range []struct {
		previous, next string
		want           bool
	}{
		{"Как мы знаем из фильма, Гай Юлий Цезарь", "Август Германик пришёл к власти", true},
		{"Работы французского художника Пьер", "Огюст Ренуар выставлялись в музеях", true},
		{"Предыдущий рассказчик упомянул Пушкин", "но началась новая тема", false},
	} {
		if got := properNameContinuesAcrossPage(test.previous, test.next); got != test.want {
			t.Errorf("properNameContinuesAcrossPage(%q, %q) = %t, want %t", test.previous, test.next, got, test.want)
		}
	}
	if !hasUnclosedParenthesis("текст (пояснение") || hasUnclosedParenthesis("(закрыто)") {
		t.Fatal("parenthesis balance predicate mismatch")
	}
	if !hasUnclosedGuillemet("текст «цитата") || hasUnclosedGuillemet("«цитата»") {
		t.Fatal("guillemet balance predicate mismatch")
	}
	if !openingQuoteContinuesUnfinishedText("предыдущее слово", " «важное продолжение") {
		t.Fatal("lowercase opening quote continuation was rejected")
	}
	if !openingQuoteUppercaseContinuesUnfinishedText("автор написал", " «Цитата продолжается") {
		t.Fatal("uppercase opening quote continuation was rejected")
	}
	if openingQuoteUppercaseContinuesUnfinishedText("предложение завершено.", " «Новая мысль") {
		t.Fatal("completed sentence continued through an opening quote")
	}
}

func TestPagesToTextKeepsContinuationAndParagraphBoundariesDistinct(t *testing.T) {
	continuation := pagesToText([][]StyledLine{{
		testStyledLine("Это незавершённое предложение", 12, 50, 250, false, false),
	}, {
		testStyledLine("продолжается на следующей странице.", 12, 50, 250, false, false),
	}})
	if continuation != "Это незавершённое предложение\nпродолжается на следующей странице." {
		t.Fatalf("continuation text = %q", continuation)
	}
	boundary := pagesToText([][]StyledLine{{
		testStyledLine("Первый абзац завершён.", 12, 50, 250, false, false),
	}, {
		testStyledLine("Следующая мысль начинается здесь.", 12, 50, 250, false, false),
	}})
	if boundary != "Первый абзац завершён.\n\nСледующая мысль начинается здесь." {
		t.Fatalf("paragraph boundary text = %q", boundary)
	}
}

func TestPagesToTextJoinsWrappedLinesAndKeepsLargeGapParagraphsSeparate(t *testing.T) {
	previous := testStyledLine("Предыдущая часть заканчивается запятой,", 12, 50, 250, false, false)
	next := testStyledLine("и продолжение текста", 12, 50, 250, false, false)
	next.GapBefore = 32
	paragraph := testStyledLine("Новый абзац после точки.", 12, 50, 250, false, false)
	paragraph.GapBefore = 32
	got := pagesToText([][]StyledLine{{previous, next, paragraph}})
	want := "Предыдущая часть заканчивается запятой, и продолжение текста\n\nНовый абзац после точки."
	if got != want {
		t.Fatalf("wrapped line / paragraph text = %q, want %q", got, want)
	}
}

func TestPagesToTextReconstructsDiscretionaryAndPreservedHyphens(t *testing.T) {
	if err := InitializeHunspell(); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		previous, next, want string
	}{
		{"пристрасти-", "лись", "пристрастились"},
		{"достопримечатель-", "ностями", "достопримечательностями"},
		{"во-", "вторых", "во-вторых"},
		{"frozen-", "thawed", "frozen-thawed"},
	} {
		got := pagesToText([][]StyledLine{{
			testStyledLine(test.previous, 12, 50, 250, false, false),
		}, {
			testStyledLine(test.next, 12, 50, 250, false, false),
		}})
		if got != test.want {
			t.Errorf("pagesToText(%q, %q) = %q, want %q", test.previous, test.next, got, test.want)
		}
	}
}

func TestLargeGapRequiresPunctuationStyleAndPosition(t *testing.T) {
	previous := testStyledLine("Продолжение предложения,", 15, 50, 490, false, false)
	next := testStyledLine("а доказательством будет результат", 15, 50, 490, false, false)
	if !largeGapContinuesSentence(previous, next) {
		t.Fatal("punctuated sentence was not continued")
	}
	completed := testStyledLine("Первый абзац окончен.", 15, 50, 490, false, false)
	if largeGapContinuesSentence(completed, next) {
		t.Fatal("completed sentence continued")
	}
	next.Left = 80
	if largeGapContinuesSentence(previous, next) {
		t.Fatal("misaligned line continued")
	}
}

func TestLargeGapRecognizesHonorificAndRejectsCompletedOrIncompatibleText(t *testing.T) {
	for _, pair := range [][2]string{
		{"Понедельник, ув. друзья, и в кабине экспресса ув.", "Александр Романов с захватывающим вопросом."},
		{"В первую очередь стоит отметить ценность тезиса ув.", "Собеседника. Идея продолжает прежнюю мысль."},
	} {
		if !largeGapContinuesSentence(testStyledLine(pair[0], 15, 50, 490, false, false), testStyledLine(pair[1], 15, 50, 490, false, false)) {
			t.Errorf("honorific continuation rejected: %q / %q", pair[0], pair[1])
		}
	}
	previous := testStyledLine("Sentence continues,", 15, 50, 490, false, false)
	next := testStyledLine("and keeps going", 15, 50, 490, false, false)
	next.Runs[0].Bold = true
	if largeGapContinuesSentence(previous, next) {
		t.Fatal("style mismatch continued across a large gap")
	}
	if !largeGapContinuesSentence(testStyledLine("Рассказчик продолжил", 15, 50, 490, false, false), testStyledLine("«важную историю»", 15, 50, 490, false, false)) {
		t.Fatal("unfinished sentence before an opening quote was not continued")
	}
	if largeGapContinuesSentence(testStyledLine("Составное слово содержитнеув.", 15, 50, 490, false, false), testStyledLine("Продолжение начинается здесь.", 15, 50, 490, false, false)) {
		t.Fatal("embedded abbreviation continued across a large gap")
	}
}

func TestPageLabelsAndOpeningTitleRules(t *testing.T) {
	lines := []StyledLine{testStyledLine("  2  ", 10, 0, 20, false, false), testStyledLine("Article", 12, 0, 70, false, false), testStyledLine("3", 10, 0, 10, false, false)}
	stripPageLabelLines(&lines, 2)
	if len(lines) != 2 || lines[0].Text() != "Article" || lines[1].Text() != "3" {
		t.Fatalf("page label filtering = %#v", lines)
	}
	if !isOpeningTitleCandidate(testStyledLine("A large title", 18, 0, 100, true, false), 12, 0) {
		t.Fatal("large first line was not a title candidate")
	}
	if isOpeningTitleCandidate(testStyledLine("Body", 12, 0, 30, false, false), 12, 0) {
		t.Fatal("body line was treated as opening title")
	}
}

func TestPageLabelsUseContentPositionAndPreserveBodyNumbers(t *testing.T) {
	pages := [][]StyledLine{
		{testStyledLine("1", 11, 0, 10, false, false), testStyledLine("Title", 22, 0, 70, false, false)},
		{testStyledLine("First content page body", 12, 0, 180, false, false), testStyledLine("2 items", 12, 0, 50, false, false), testStyledLine("2", 11, 0, 10, false, false)},
		{testStyledLine("3", 11, 0, 10, false, false), testStyledLine("Second content page body", 12, 0, 180, false, false)},
	}
	stripPageLabelsByContentPosition(pages)
	if len(pages[0]) != 1 || pages[0][0].Text() != "Title" {
		t.Fatalf("first page labels = %#v", pages[0])
	}
	if len(pages[1]) != 2 || pages[1][1].Text() != "2 items" {
		t.Fatalf("content page numbers = %#v", pages[1])
	}
	if len(pages[2]) != 1 || pages[2][0].Text() != "Second content page body" {
		t.Fatalf("third page labels = %#v", pages[2])
	}
}

func TestQuoteStackRestoresSpaceAfterClosingQuote(t *testing.T) {
	line := TextLineFromWords([]Word{
		{Text: "«цитата»", BBox: NewRect(0, 0, 40, 12), AvgFontSize: 12},
		{Text: "дальше", BBox: NewRect(40, 0, 35, 12), AvgFontSize: 12},
	})
	styled := textLinesToStyledLines([]TextLine{line})
	if len(styled) != 1 || styled[0].Text() != "«цитата» дальше" {
		t.Fatalf("quote boundary spacing = %#v", styled)
	}
}

func TestQuoteRunDoesNotInventSpaceWithoutWordBoundary(t *testing.T) {
	var chars []TextChar
	for index, character := range []rune("«цитата»") {
		chars = append(chars, TextChar{Char: character, BBox: NewRect(float32(index*6), 0, 6, 12), FontSize: 12, Sequence: 1})
	}
	for index, character := range []rune("дальше") {
		chars = append(chars, TextChar{Char: character, BBox: NewRect(float32((index+8)*6), 0, 6, 12), FontSize: 12, Sequence: 2, IsItalic: true})
	}
	line := TextLineFromWords([]Word{WordFromChars(chars)})
	styled := textLinesToStyledLines([]TextLine{line})
	if len(styled) != 1 || styled[0].Text() != "«цитата»дальше" {
		t.Fatalf("same-word quote spacing = %#v", styled)
	}
}

func TestQuoteRunRestoresSpaceAfterCurlyClosingQuote(t *testing.T) {
	var chars []TextChar
	for index, character := range []rune("„цитата“") {
		chars = append(chars, TextChar{Char: character, BBox: NewRect(float32(index*6), 0, 6, 12), FontSize: 12, Sequence: 1})
	}
	for index, character := range []rune("дальше") {
		chars = append(chars, TextChar{Char: character, BBox: NewRect(float32((index+8)*6), 0, 6, 12), FontSize: 12, Sequence: 2, IsItalic: true})
	}
	line := TextLineFromWords([]Word{WordFromChars(chars)})
	styled := textLinesToStyledLines([]TextLine{line})
	if len(styled) != 1 || styled[0].Text() != "„цитата“ дальше" {
		t.Fatalf("curly quote spacing = %#v", styled)
	}
}

func TestQuoteRuleMarksAndExpandsQuoteSpansAcrossImage(t *testing.T) {
	start := testStyledLine("Quoted start,", 12, 75, 300, false, false)
	start.Y, start.QuoteMember = 400, true
	middle := testStyledLine("ordinary aligned text", 12, 75, 300, false, false)
	middle.Y = 350
	end := testStyledLine("quoted ending.", 12, 75, 300, false, false)
	end.Y, end.QuoteMember = 300, true
	ruleLines := []StyledLine{middle}
	markLinesWithQuoteRules(ruleLines, []Rect{NewRect(50, 320, 3, 100)})
	if !ruleLines[0].QuoteMember {
		t.Fatal("line inside quote rule was not marked")
	}
	pages := [][]StyledLine{{start, middle, end}}
	imageY := float32(325)
	images := [][]PositionedImage{{{Y: &imageY}}}
	expandQuoteSpans(pages, images)
	if !pages[0][1].QuoteMember || !images[0][0].QuoteMember {
		t.Fatalf("quote span was not expanded: %#v %#v", pages, images)
	}
}

func TestQuoteSpanExpandsAcrossPageBoundaryAndKeepsOutsideTextUnmarked(t *testing.T) {
	start := testStyledLine("Quoted passage begins,", 12, 60, 300, false, false)
	start.Y, start.QuoteMember = 300, true
	continued := testStyledLine("continues on next page.", 12, 54, 300, false, false)
	continued.Y = 400
	end := testStyledLine("last quoted sentence.", 12, 54, 300, false, false)
	end.Y, end.QuoteMember = 350, true
	after := testStyledLine("Ordinary text after quote.", 12, 50, 300, false, false)
	after.Y = 300
	pages := [][]StyledLine{{start}, {continued, end, after}}
	imageY := float32(375)
	images := [][]PositionedImage{{}, {{Y: &imageY}}}
	expandQuoteSpans(pages, images)
	if !pages[1][0].QuoteMember || !pages[1][1].QuoteMember || pages[1][2].QuoteMember {
		t.Fatalf("page-spanning quote membership = %#v", pages[1])
	}
	if !images[1][0].QuoteMember {
		t.Fatal("image inside page-spanning quote was not marked")
	}
}

func TestMergeWrappedTitleLines(t *testing.T) {
	pages := [][]StyledLine{{
		testStyledLine("A wrapped", 18, 50, 180, true, false),
		testStyledLine("title", 18, 50, 120, true, false),
		testStyledLine("body starts here.", 12, 50, 180, false, false),
	}}
	mergeWrappedTitleLines(pages)
	if len(pages[0]) != 2 || pages[0][0].Text() != "A wrapped title" {
		t.Fatalf("merged title lines = %#v", pages[0])
	}
}

func testStyledLine(text string, size, left, right float32, bold, italic bool) StyledLine {
	return StyledLine{Runs: []StyledRun{{Text: text, Bold: bold, Italic: italic}}, Size: size, Left: left, Right: right}
}

func decimalTestWord(text string, x, width, size float32) Word {
	chars := make([]TextChar, 0, len(text))
	charWidth := width / float32(len(text))
	for index, character := range text {
		chars = append(chars, TextChar{Char: character, BBox: NewRect(x+float32(index)*charWidth, 0, charWidth, size), FontSize: size})
	}
	word := WordFromChars(chars)
	word.BBox = NewRect(x, 0, width, size)
	return word
}

func TestStandaloneDashAfterQuestionMarkKeepsSpaceAndParagraphBreak(t *testing.T) {
	quoteText := "— Мир может быть непознаваем, но быть при этом вполне материален?-"
	nextText := "но, если будем интеллектуально последовательны"

	quote := testStyledLine(quoteText, 15, 85, 500, false, true)
	next := testStyledLine(nextText, 15, 85, 500, false, false)
	next.GapBefore = 35
	pages := [][]StyledLine{{quote, next}}

	wantHTML := "<p><em>" + quoteText + "</em></p>\n<p>" + nextText + "</p>"
	if got := LinesToHTML(pages); got != wantHTML {
		t.Errorf("large-gap HTML = %q, want %q", got, wantHTML)
	}
	if got := pagesToText(pages); got != quoteText+"\n\n"+nextText {
		t.Errorf("large-gap FullText = %q", got)
	}
	markdown := HTMLToMarkdown(LinesToHTML(pages))
	if !strings.Contains(markdown, "_— Мир") || strings.Contains(markdown, "?-_но") {
		t.Errorf("Markdown emphasis delimiter broken: %q", markdown)
	}

	normalGapNext := next
	normalGapNext.GapBefore = 20
	normalPages := [][]StyledLine{{quote, normalGapNext}}
	normalHTML := LinesToHTML(normalPages)
	if strings.Contains(normalHTML, "?-но") || strings.Contains(normalHTML, "?но") {
		t.Errorf("normal-gap HTML glued words across standalone dash: %q", normalHTML)
	}
	if !strings.Contains(normalHTML, "</em> но,") && !strings.Contains(normalHTML, "</em> но") {
		t.Errorf("normal-gap HTML missing separator space: %q", normalHTML)
	}
	if got := pagesToText(normalPages); strings.Contains(got, "?-но") || strings.Contains(got, "?но") {
		t.Errorf("normal-gap FullText glued words: %q", got)
	}
}

func TestTextLinesToStyledLinesKeepsWordHyphenUnspaced(t *testing.T) {
	makeWord := func(text string, x, width float32, sequence uint64) Word {
		runes := []rune(text)
		chars := make([]TextChar, 0, len(runes))
		charWidth := width / float32(len(runes))
		for index, character := range runes {
			chars = append(chars, TextChar{
				Char: character, BBox: NewRect(x+float32(index)*charWidth, 0, charWidth, 15),
				FontSize: 15, FontWeight: FontWeightNormal, IsItalic: true, Sequence: sequence,
			})
		}
		return WordFromChars(chars)
	}
	for _, parts := range [][2]string{{"30", "-"}, {"по", "-"}} {
		hyphenLine := TextLineFromWords([]Word{
			makeWord(parts[0], 0, 20, 40),
			makeWord(parts[1], 20, 5, 41),
		})
		if got := textLinesToStyledLines([]TextLine{hyphenLine})[0].Text(); got != parts[0]+parts[1] {
			t.Errorf("attached hyphen spacing = %q, want %q", got, parts[0]+parts[1])
		}
	}
}
