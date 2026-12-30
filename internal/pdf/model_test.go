package pdf

import "testing"

func TestWordFromCharsMatchesTextBlockAggregates(t *testing.T) {
	bold := TextChar{Char: 'A', BBox: NewRect(10, 20, 5, 10), FontName: "Zeta Bold", FontSize: 10, FontWeight: FontWeightBold, RotationDegrees: 90}
	italic := TextChar{Char: 'б', BBox: NewRect(15, 20, 7, 12), FontName: "Alpha", FontSize: 14, IsItalic: true, RotationDegrees: 90}
	word := WordFromChars([]TextChar{bold, italic})

	if word.Text != "Aб" || word.BBox != (Rect{X: 10, Y: 20, Width: 12, Height: 12}) {
		t.Fatalf("word text/bbox = %q/%#v", word.Text, word.BBox)
	}
	if word.AvgFontSize != 12 || word.DominantFont != "Alpha" || !word.IsBold || !word.IsItalic {
		t.Fatalf("word style aggregates = %#v", word)
	}
	if word.RotationDegrees != 90 || word.Sequence != 0 || len(word.Chars) != 2 {
		t.Fatalf("word rotation/sequence/chars = %#v", word)
	}

	italic.RotationDegrees = 0
	italic.MCID = uint32Pointer(9)
	word = WordFromChars([]TextChar{bold, italic})
	if word.RotationDegrees != 0 || word.MCID != nil {
		t.Fatalf("mixed rotation/MCID aggregate = %#v", word)
	}
}

func TestFontWeightTreatsSemiBoldAsBold(t *testing.T) {
	if !FontWeightSemiBold.IsBold() || FontWeightMedium.IsBold() {
		t.Fatalf("font weight bold threshold differs from pdf_oxide: semibold=%t medium=%t", FontWeightSemiBold.IsBold(), FontWeightMedium.IsBold())
	}
}

func TestWordFromCharsFontTiesResolveLexically(t *testing.T) {
	word := WordFromChars([]TextChar{
		{Char: 'x', BBox: NewRect(0, 0, 1, 1), FontName: "z-font", FontSize: 10},
		{Char: 'y', BBox: NewRect(1, 0, 1, 1), FontName: "a-font", FontSize: 10},
	})
	if word.DominantFont != "a-font" {
		t.Fatalf("dominant font = %q", word.DominantFont)
	}
}

func TestTextLineFromWordsKeepsTextAndGeometrySynchronized(t *testing.T) {
	line := TextLineFromWords([]Word{
		{Text: "first", BBox: NewRect(10, 20, 25, 10)},
		{Text: "second", BBox: NewRect(40, 18, 30, 12)},
	})
	if line.Text != "first second" || line.BBox != (Rect{X: 10, Y: 18, Width: 60, Height: 12}) {
		t.Fatalf("line text/bbox = %q/%#v", line.Text, line.BBox)
	}
	line.Words = line.Words[:1]
	line.Sync()
	if line.Text != "first" || line.BBox != line.Words[0].BBox {
		t.Fatalf("synced line = %#v", line)
	}
}

func TestRectNormalizesAndComputesIntersection(t *testing.T) {
	left := NewRect(12, 14, -8, -9)
	if left != (Rect{X: 4, Y: 5, Width: 8, Height: 9}) {
		t.Fatalf("normalized rectangle = %#v", left)
	}
	if area := left.IntersectionArea(NewRect(8, 8, 8, 8)); area != 24 {
		t.Fatalf("intersection area = %v", area)
	}
}

func uint32Pointer(value uint32) *uint32 { return &value }
