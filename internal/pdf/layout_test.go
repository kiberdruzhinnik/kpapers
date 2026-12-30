package pdf

import "testing"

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
		{"PDF", "файл", 0, true},
		{"строка", "12", 0, true},
		{"12", "лет", 0, true},
		{"слово", "следующее", 1, false},
	} {
		if got := shouldInsertWordSpace(test.previous, test.next, test.gap, 12); got != test.want {
			t.Errorf("shouldInsertWordSpace(%q, %q, %v) = %t, want %t", test.previous, test.next, test.gap, got, test.want)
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
