// Package pdf bridges pdf_oxide and applies publication extraction policy.
package pdf

import "strings"

// Rect is a page-space rectangle with a lower-left origin and a y axis that
// increases upward, matching pdf_oxide geometry.
type Rect struct {
	X      float32
	Y      float32
	Width  float32
	Height float32
}

func NewRect(x, y, width, height float32) Rect {
	if width < 0 {
		x += width
		width = -width
	}
	if height < 0 {
		y += height
		height = -height
	}
	return Rect{X: x, Y: y, Width: width, Height: height}
}

func (rect Rect) Left() float32   { return rect.X }
func (rect Rect) Right() float32  { return rect.X + rect.Width }
func (rect Rect) Top() float32    { return rect.Y }
func (rect Rect) Bottom() float32 { return rect.Y + rect.Height }
func (rect Rect) Area() float32   { return rect.Width * rect.Height }

func (rect Rect) Union(other Rect) Rect {
	x := min(rect.Left(), other.Left())
	y := min(rect.Top(), other.Top())
	right := max(rect.Right(), other.Right())
	bottom := max(rect.Bottom(), other.Bottom())
	return NewRect(x, y, right-x, bottom-y)
}

func (rect Rect) IntersectionArea(other Rect) float32 {
	width := min(rect.Right(), other.Right()) - max(rect.Left(), other.Left())
	height := min(rect.Bottom(), other.Bottom()) - max(rect.Top(), other.Top())
	if width <= 0 || height <= 0 {
		return 0
	}
	return width * height
}

// FontWeight follows PDF's 100–900 weight scale.
type FontWeight uint16

const (
	FontWeightThin       FontWeight = 100
	FontWeightExtraLight FontWeight = 200
	FontWeightLight      FontWeight = 300
	FontWeightNormal     FontWeight = 400
	FontWeightMedium     FontWeight = 500
	FontWeightSemiBold   FontWeight = 600
	FontWeightBold       FontWeight = 700
	FontWeightExtraBold  FontWeight = 800
	FontWeightBlack      FontWeight = 900
)

func (weight FontWeight) IsBold() bool { return weight >= FontWeightSemiBold }

// TextChar is one positioned glyph in a PDF text run.
type TextChar struct {
	Char            rune
	BBox            Rect
	FontName        string
	FontSize        float32
	FontWeight      FontWeight
	IsItalic        bool
	IsMonospace     bool
	Color           [3]float32
	StrokeColor     *[3]float32
	RenderMode      uint8
	MCID            *uint32
	Synthetic       bool
	Sequence        uint64
	RotationDegrees float32
	OriginX         float32
	OriginY         float32
	RenderedAdvance float32
}

func (character TextChar) IsVisible() bool {
	return character.RenderMode != 3 && character.RenderMode != 7
}

// Word is a text block built from the characters that make up a word.
type Word struct {
	Chars               []TextChar
	BBox                Rect
	Text                string
	HasReplacementGlyph bool
	AvgFontSize         float32
	DominantFont        string
	IsBold              bool
	IsItalic            bool
	MCID                *uint32
	Sequence            uint64
	RotationDegrees     float32
	PageRotationApplied int
}

// WordFromChars mirrors pdf_oxide's TextBlock::from_chars aggregate fields.
// An empty slice yields a zero-value word; callers should omit empty words.
func WordFromChars(chars []TextChar) Word {
	if len(chars) == 0 {
		return Word{}
	}

	word := Word{
		Chars:       append([]TextChar(nil), chars...),
		BBox:        chars[0].BBox,
		AvgFontSize: chars[0].FontSize,
		Text:        string(chars[0].Char),
	}
	fontCounts := make(map[string]int, len(chars))
	fontCounts[chars[0].FontName] = 1
	word.IsBold = chars[0].FontWeight.IsBold()
	word.IsItalic = chars[0].IsItalic
	word.RotationDegrees = chars[0].RotationDegrees
	rotationMatches := true
	word.MCID = chars[0].MCID
	mcidMatches := true

	for index := 1; index < len(chars); index++ {
		character := chars[index]
		word.Text += string(character.Char)
		word.BBox = word.BBox.Union(character.BBox)
		word.AvgFontSize += character.FontSize
		fontCounts[character.FontName]++
		word.IsBold = word.IsBold || character.FontWeight.IsBold()
		word.IsItalic = word.IsItalic || character.IsItalic
		rotationMatches = rotationMatches && character.RotationDegrees == word.RotationDegrees
		mcidMatches = mcidMatches && sameMCID(word.MCID, character.MCID)
	}
	word.AvgFontSize /= float32(len(chars))
	if !rotationMatches {
		word.RotationDegrees = 0
	}
	if !mcidMatches {
		word.MCID = nil
	}

	for font, count := range fontCounts {
		if count > fontCounts[word.DominantFont] || (count == fontCounts[word.DominantFont] && font < word.DominantFont) {
			word.DominantFont = font
		}
	}
	return word
}

func sameMCID(left, right *uint32) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

// TextLine contains the words assigned to one extracted baseline.
type TextLine struct {
	Words []Word
	BBox  Rect
	Text  string
}

func TextLineFromWords(words []Word) TextLine {
	line := TextLine{Words: append([]Word(nil), words...)}
	line.Sync()
	return line
}

// Sync recalculates the line's text and bounding box from its words.
func (line *TextLine) Sync() {
	if len(line.Words) == 0 {
		line.Text = ""
		line.BBox = Rect{}
		return
	}
	line.BBox = line.Words[0].BBox
	texts := make([]string, len(line.Words))
	for index, word := range line.Words {
		line.BBox = line.BBox.Union(word.BBox)
		texts[index] = word.Text
	}
	line.Text = strings.Join(texts, " ")
}

// ExtractedText is the final publication output for one PDF.
type ExtractedText struct {
	FullText  string
	HTML      string
	Markdown  string
	FirstPage string
	PageCount int
}

type StyledRun struct {
	Text   string
	Bold   bool
	Italic bool
}

type StyledLine struct {
	Runs        []StyledRun
	Size        float32
	GapBefore   float32
	Left        float32
	Right       float32
	Y           float32
	QuoteMember bool
}

func (line StyledLine) Text() string {
	var text strings.Builder
	for _, run := range line.Runs {
		text.WriteString(run.Text)
	}
	return text.String()
}

type PositionedImage struct {
	Y           *float32
	HTML        string
	QuoteMember bool
}

type ImageBudget struct {
	Count       int
	Pixels      uint64
	InlineBytes int
}
