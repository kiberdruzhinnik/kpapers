package pdf

import "strings"

import "testing"

func TestBuildPageLayoutAssignsWordsAndCharactersToLines(t *testing.T) {
	styles := map[string]FontStyle{"Body": {Bold: true, Italic: true}}
	page := buildPageLayout(2,
		[]nativeLineRecord{{Text: "Hello world", BBox: NewRect(10, 20, 70, 12), Words: 2}},
		[]nativeWordRecord{
			{Text: "Hello", BBox: NewRect(10, 20, 30, 12), FontName: "Body", FontSize: 12, Sequence: 5},
			{Text: "world", BBox: NewRect(43, 20, 37, 12), FontName: "Body", FontSize: 12, Sequence: 5},
		},
		[]nativeCharRecord{
			{Char: 'H', BBox: NewRect(10, 20, 6, 12), FontName: "Body", FontSize: 12},
			{Char: 'e', BBox: NewRect(16, 20, 6, 12), FontName: "Body", FontSize: 12},
			{Char: 'l', BBox: NewRect(22, 20, 6, 12), FontName: "Body", FontSize: 12},
			{Char: 'l', BBox: NewRect(28, 20, 6, 12), FontName: "Body", FontSize: 12},
			{Char: 'o', BBox: NewRect(34, 20, 6, 12), FontName: "Body", FontSize: 12},
			{Char: 'w', BBox: NewRect(43, 20, 6, 12), FontName: "Body", FontSize: 12},
			{Char: 'o', BBox: NewRect(49, 20, 6, 12), FontName: "Body", FontSize: 12},
			{Char: 'r', BBox: NewRect(55, 20, 6, 12), FontName: "Body", FontSize: 12},
			{Char: 'l', BBox: NewRect(61, 20, 6, 12), FontName: "Body", FontSize: 12},
			{Char: 'd', BBox: NewRect(67, 20, 6, 12), FontName: "Body", FontSize: 12},
		}, styles)

	if page.Index != 2 || len(page.Lines) != 1 || page.Lines[0].Text != "Hello world" {
		t.Fatalf("page line layout = %#v", page)
	}
	if len(page.Lines[0].Words) != 2 || page.Lines[0].Words[0].Text != "Hello" || page.Lines[0].Words[1].Text != "world" {
		t.Fatalf("assigned words = %#v", page.Lines[0].Words)
	}
	if !page.Lines[0].Words[0].IsBold || !page.Lines[0].Words[0].IsItalic {
		t.Fatalf("font style fallback = %#v", page.Lines[0].Words[0])
	}
	if page.Consistency.MissingCharacters != 0 || page.Consistency.FallbackLineCount != 0 {
		t.Fatalf("line consistency = %#v", page.Consistency)
	}
}

func TestBuildPageLayoutUsesSyntheticFallbackForMissingBindingChars(t *testing.T) {
	page := buildPageLayout(0,
		[]nativeLineRecord{{Text: "complete line", BBox: NewRect(8, 24, 90, 12), Words: 2}},
		[]nativeWordRecord{
			{Text: "complete", BBox: NewRect(8, 24, 52, 12), FontName: "Body", FontSize: 12},
			{Text: "line", BBox: NewRect(64, 24, 34, 12), FontName: "Body", FontSize: 12},
		},
		[]nativeCharRecord{{Char: 'c', BBox: NewRect(8, 24, 6, 12), FontName: "Body", FontSize: 12}},
		map[string]FontStyle{})

	if page.Lines[0].Text != "complete line" || page.Consistency.MissingCharacters != 0 {
		t.Fatalf("fallback lost source text: page=%#v", page)
	}
	if page.Consistency.FallbackLineCount != 0 || page.Consistency.FallbackWordCount != 2 {
		t.Fatalf("fallback stats = %#v", page.Consistency)
	}
	for _, character := range page.Lines[0].Words[0].Chars {
		if !character.Synthetic {
			t.Fatalf("fallback character was not marked synthetic: %#v", character)
		}
	}
}

func TestBuildPageLayoutTokenFallbackPreservesNativeLineWordOrder(t *testing.T) {
	page := buildPageLayout(0,
		[]nativeLineRecord{{Text: "alpha beta", BBox: NewRect(10, 20, 70, 12), Words: 2}},
		[]nativeWordRecord{
			{Text: "beta", BBox: NewRect(10, 20, 30, 12), FontName: "Body", FontSize: 12},
			{Text: "alpha", BBox: NewRect(45, 20, 35, 12), FontName: "Body", FontSize: 12},
		},
		nil, map[string]FontStyle{})

	if len(page.Lines) != 1 || page.Lines[0].Text != "alpha beta" {
		t.Fatalf("line token fallback = %#v", page.Lines)
	}
	if len(page.Lines[0].Words) != 2 || page.Lines[0].Words[0].Text != "alpha" || page.Lines[0].Words[1].Text != "beta" {
		t.Fatalf("line words = %#v", page.Lines[0].Words)
	}
	if page.Consistency.FallbackLineCount != 1 || page.Consistency.MissingCharacters != 0 {
		t.Fatalf("line consistency = %#v", page.Consistency)
	}
}

func TestBuildWordSortsCharactersByContentSequence(t *testing.T) {
	word, synthetic := buildWord(nativeWordRecord{Text: "AB", BBox: NewRect(0, 0, 12, 10), FontName: "Body", FontSize: 10}, []nativeCharRecord{
		{Char: 'B', BBox: NewRect(0, 0, 6, 10), FontName: "Body", Sequence: 2},
		{Char: 'A', BBox: NewRect(6, 0, 6, 10), FontName: "Body", Sequence: 1},
	}, map[string]FontStyle{})
	if synthetic || word.Text != "AB" {
		t.Fatalf("ordered chars = %q, synthetic=%t", word.Text, synthetic)
	}
}

func TestParseStructuredFontStylesMergesRepeatedFonts(t *testing.T) {
	styles, err := parseStructuredFontStyles(`{"regions":[{"spans":[{"text":"bold","font_name":"Body","font_weight":"SemiBold","is_italic":false},{"text":"italic","font_name":"Body","font_weight":"Normal","is_italic":true},{"text":"plain","font_name":"","font_weight":"Normal","is_italic":false}]}],"elements":[{"style":{"font_family":"Legacy","bold":true,"italic":false}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if styles["Body"] != (FontStyle{Bold: true, Italic: true}) || styles["Legacy"] != (FontStyle{Bold: true}) || len(styles) != 2 {
		t.Fatalf("font styles = %#v", styles)
	}
}

func TestBuildWordStrokeBoldRenderModesPropagateToRuns(t *testing.T) {
	styledWord := func(text string, x, width float32, sequence uint64, renderMode uint8, metaBold bool) Word {
		runes := []rune(text)
		chars := make([]nativeCharRecord, 0, len(runes))
		charWidth := width / float32(len(runes))
		for index, character := range runes {
			chars = append(chars, nativeCharRecord{
				Char: character, BBox: NewRect(x+float32(index)*charWidth, 0, charWidth, 12),
				FontName: "BodyLight", FontSize: 12, Sequence: sequence, RenderMode: renderMode,
			})
		}
		styles := map[string]FontStyle{}
		if metaBold {
			styles["BodyLight"] = FontStyle{Bold: true}
		}
		word, _ := buildWord(nativeWordRecord{
			Text: text, BBox: NewRect(x, 0, width, 12), FontName: "BodyLight", FontSize: 12, Sequence: sequence, Bold: metaBold,
		}, chars, styles)
		return word
	}

	words := []Word{
		styledWord("А как я могу сравнивать", 0, 180, 30, 0, false),
		styledWord("свой нынешний труд", 186, 140, 33, 2, false),
	}
	line := textLinesToStyledLines([]TextLine{TextLineFromWords(words)})
	html := LinesToHTML([][]StyledLine{line})
	if html != "<p>А как я могу сравнивать <strong>свой нынешний труд</strong></p>" {
		t.Errorf("inline stroke-bold HTML = %q", html)
	}
	if md := HTMLToMarkdown(html); md != "А как я могу сравнивать **свой нынешний труд**" {
		t.Errorf("inline stroke-bold Markdown = %q", md)
	}

	merged := textLinesToStyledLines([]TextLine{TextLineFromWords([]Word{
		styledWord("один", 0, 40, 10, 0, true),
		styledWord("два", 45, 40, 11, 2, false),
		styledWord("три", 90, 40, 12, 6, false),
	})})
	mergedHTML := LinesToHTML([][]StyledLine{merged})
	if mergedHTML != "<p><strong>один два три</strong></p>" || strings.Contains(mergedHTML, "<strong><strong>") {
		t.Errorf("merged metadata+stroke bold HTML = %q", mergedHTML)
	}

	invisibleMode := textLinesToStyledLines([]TextLine{TextLineFromWords([]Word{
		styledWord("обычный", 0, 70, 20, 3, false),
	})})
	if got := LinesToHTML([][]StyledLine{invisibleMode}); strings.Contains(got, "<strong>") {
		t.Errorf("RenderMode 3 produced bold: %q", got)
	}
}
