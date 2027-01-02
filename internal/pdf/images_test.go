package pdf

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"testing"
)

func TestImageBudgetEnforcesPerImageAndDocumentLimits(t *testing.T) {
	budget := &ImageBudget{}
	if !ImageWithinBudget(2000, 2000, budget) || budget.Pixels != 4_000_000 {
		t.Fatalf("first image budget = %#v", budget)
	}
	if ImageWithinBudget(3000, 3000, budget) {
		t.Fatal("image above the per-image pixel limit was accepted")
	}
	for index := 0; index < 7; index++ {
		if !ImageWithinBudget(2000, 2000, budget) {
			t.Fatalf("document rejected image %d before the total pixel limit: %#v", index+2, budget)
		}
	}
	if budget.Pixels != maxPDFTotalImagePixels {
		t.Fatalf("document pixel budget = %#v", budget)
	}
	if ImageWithinBudget(1, 1, budget) {
		t.Fatal("image above the document pixel limit was accepted")
	}
	for _, dimensions := range [][2]int{{0, 1}, {1, 0}, {-1, 2}, {maxPDFImageDimension + 1, 1}} {
		if ImageWithinBudget(dimensions[0], dimensions[1], &ImageBudget{}) {
			t.Errorf("invalid dimensions %v were accepted", dimensions)
		}
	}
}

func TestImageBudgetLimitsImageCount(t *testing.T) {
	budget := &ImageBudget{}
	for index := 0; index < maxPDFImageCount; index++ {
		if !ReserveImageSlot(budget) {
			t.Fatalf("image slot %d was rejected", index+1)
		}
	}
	if ReserveImageSlot(budget) || budget.Count != maxPDFImageCount {
		t.Fatalf("image count budget = %#v", budget)
	}
}

func TestInlineImageBudget(t *testing.T) {
	budget := &ImageBudget{}
	if !InlineImageWithinBudget(strings.Repeat("a", maxPDFInlineImageBytes-1), budget) {
		t.Fatal("payload under the inline byte budget was rejected")
	}
	if !InlineImageWithinBudget("b", budget) || budget.InlineBytes != maxPDFInlineImageBytes {
		t.Fatalf("inline budget = %#v", budget)
	}
	if InlineImageWithinBudget("c", budget) {
		t.Fatal("payload above the inline byte budget was accepted")
	}
}

func TestOptimizePDFImageDecodesPngAlphaAndEmitsBaselineJpeg(t *testing.T) {
	pngImage := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			pngImage.SetNRGBA(x, y, color.NRGBA{R: 255, A: 128})
		}
	}
	var source bytes.Buffer
	if err := png.Encode(&source, pngImage); err != nil {
		t.Fatal(err)
	}
	uri, width, height, keep, err := OptimizePDFImage(PDFImageRecord{
		Width: 16, Height: 8, Format: "png", Data: source.Bytes(),
	})
	if err != nil || !keep || width != 16 || height != 8 {
		t.Fatalf("optimized PNG = (%q, %d, %d, %t, %v)", uri[:min(len(uri), 40)], width, height, keep, err)
	}
	if !strings.HasPrefix(uri, "data:image/jpeg;base64,") {
		t.Fatalf("image URI prefix = %q", uri[:min(len(uri), 40)])
	}
	encoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "data:image/jpeg;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	decoded, _, err := image.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Bounds().Size(); got != image.Pt(width, height) {
		t.Fatalf("decoded JPEG size = %v", got)
	}
	red, green, blue, _ := decoded.At(8, 4).RGBA()
	if red < 0xf000 || green < 0x7000 || green > 0x9000 || blue < 0x7000 || blue > 0x9000 {
		t.Fatalf("transparent red was not blended onto white: %04x %04x %04x", red, green, blue)
	}
}

func TestOptimizeDecodedImageUsesRounded1200PixelResize(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 1600, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 1600; x++ {
			source.SetRGBA(x, y, color.RGBA{R: 40, G: 100, B: 210, A: 255})
		}
	}
	uri, width, height, err := OptimizeDecodedImage(source)
	if err != nil {
		t.Fatal(err)
	}
	if width != 1200 || height != 2 || !strings.HasPrefix(uri, "data:image/jpeg;base64,") {
		t.Fatalf("resized output = (%d, %d, %q)", width, height, uri[:min(len(uri), 40)])
	}
}

func TestOptimizePDFImageDecodesJpegRecords(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 20, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			source.SetRGBA(x, y, color.RGBA{R: 30, G: 160, B: 90, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, source, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	uri, width, height, keep, err := OptimizePDFImage(PDFImageRecord{Width: 20, Height: 10, Format: "jpeg", Data: encoded.Bytes()})
	if err != nil || !keep || width != 20 || height != 10 || !strings.HasPrefix(uri, "data:image/jpeg;base64,") {
		t.Fatalf("optimized JPEG = (%d, %d, %t, %v)", width, height, keep, err)
	}
}

func TestDecodePDFImageSupportsGrayRGBAndCMYKRawPixels(t *testing.T) {
	for _, test := range []struct {
		name       string
		colorspace string
		data       []byte
		want       color.RGBA
	}{
		{"gray", "DeviceGray", []byte{128}, color.RGBA{R: 128, G: 128, B: 128, A: 255}},
		{"rgb", "DeviceRGB", []byte{10, 20, 30}, color.RGBA{R: 10, G: 20, B: 30, A: 255}},
		{"cmyk", "DeviceCMYK", []byte{0, 255, 255, 0}, color.RGBA{R: 255, G: 0, B: 0, A: 255}},
	} {
		t.Run(test.name, func(t *testing.T) {
			decoded, err := decodePDFImage(PDFImageRecord{Width: 1, Height: 1, Format: "JPX", Colorspace: test.colorspace, BitsPerComponent: 8, Data: test.data})
			if err != nil {
				t.Fatal(err)
			}
			if got := color.RGBAModel.Convert(decoded.At(0, 0)).(color.RGBA); got != test.want {
				t.Fatalf("raw pixel = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestProcessPDFImageRecordsChargesBudgetsAndPreservesPlacement(t *testing.T) {
	placement := NewRect(10, 20, 30, 40)
	record := PDFImageRecord{
		Width: 2, Height: 2, Format: "raw", Colorspace: "DeviceRGB", BitsPerComponent: 8,
		Data: []byte{30, 40, 50, 60, 70, 80, 90, 100, 110, 120, 130, 140}, Placement: &placement,
	}
	budget := &ImageBudget{}
	images := processPDFImageRecords([]PDFImageRecord{record}, budget)
	if len(images) != 1 || images[0].Y == nil || *images[0].Y != 40 || !isSafeInlineJPEGImageMarkup(images[0].HTML) {
		t.Fatalf("positioned PDF image = %#v", images)
	}
	if budget.Count != 1 || budget.Pixels != 4 || budget.InlineBytes != len(images[0].HTML) {
		t.Fatalf("PDF image budget = %#v", budget)
	}
}

func TestOptimizePDFImageRejectsOversizedAndMalformedRecords(t *testing.T) {
	for _, record := range []PDFImageRecord{
		{Width: maxPDFImageDimension + 1, Height: 1, Format: "png", Data: []byte("not decoded")},
		{Width: 2, Height: 1, Format: "raw", Colorspace: "DeviceRGB", BitsPerComponent: 8, Data: []byte{1, 2, 3}},
		{Width: 1, Height: 1, Format: "raw", Colorspace: "DeviceRGB", BitsPerComponent: 16, Data: []byte{1, 2, 3}},
	} {
		if _, _, _, _, err := OptimizePDFImage(record); err == nil {
			t.Errorf("invalid record was accepted: %#v", record)
		}
	}
}

func TestSkladchikBannerDetectionKeepsOrdinaryCharts(t *testing.T) {
	banner := image.NewNRGBA(image.Rect(0, 0, 480, 40))
	colors := []color.NRGBA{
		{R: 220, G: 20, B: 20, A: 255},
		{R: 220, G: 120, B: 20, A: 255},
		{R: 220, G: 180, B: 20, A: 255},
		{R: 20, G: 180, B: 20, A: 255},
		{R: 20, G: 180, B: 180, A: 255},
		{R: 20, G: 20, B: 200, A: 255},
	}
	for y := 0; y < 40; y++ {
		for x := 0; x < 80; x++ {
			bucket := min(x/12, len(colors)-1)
			banner.SetNRGBA(x, y, colors[bucket])
		}
		for x := 100; x < 220; x++ {
			banner.SetNRGBA(x, y, color.NRGBA{R: 230, G: 100, B: 20, A: 255})
		}
	}
	if !isSkladchikBanner(banner) {
		t.Fatal("representative Skladchik banner was not recognized")
	}
	chart := image.NewNRGBA(image.Rect(0, 0, 645, 57))
	for y := 0; y < 57; y++ {
		for x := 0; x < 645; x++ {
			chart.SetNRGBA(x, y, color.NRGBA{R: 30, G: 80, B: 190, A: 255})
		}
	}
	if isSkladchikBanner(chart) {
		t.Fatal("ordinary blue chart was removed as a banner")
	}
}

func TestInlineJPEGMarkupRequiresFixedDataURIShape(t *testing.T) {
	markup, ok := inlineJPEGImageHTML("data:image/jpeg;base64,YQ==", 12, 8)
	if !ok || !isSafeInlineJPEGImageMarkup(markup) {
		t.Fatalf("valid image markup rejected: %q", markup)
	}
	for _, invalid := range []string{
		"<img src=\"https://example.com/image.jpg\" alt=\"\" width=\"12\" height=\"8\" style=\"max-width:100%;height:auto\">",
		"<img src=\"data:image/jpeg;base64,YQ==\" alt=\"x\" width=\"12\" height=\"8\" style=\"max-width:100%;height:auto\">",
		"<img src=\"data:image/jpeg;base64,YQ==\" onerror=\"alert(1)\" alt=\"\" width=\"12\" height=\"8\" style=\"max-width:100%;height:auto\">",
		"<img src=\"data:image/jpeg;base64,YQ==\" alt=\"\" width=\"1201\" height=\"8\" style=\"max-width:100%;height:auto\">",
	} {
		if isSafeInlineJPEGImageMarkup(invalid) {
			t.Errorf("unsafe image markup accepted: %s", invalid)
		}
	}
	if _, ok := inlineJPEGImageHTML("https://example.test/image.jpg", 12, 8); ok {
		t.Fatal("external image URL was accepted")
	}
	if _, ok := inlineJPEGImageHTML("data:image/jpeg;base64,YQ==\" onerror=\"alert(1)", 12, 8); ok {
		t.Fatal("image attribute injection was accepted")
	}
}

func TestVectorFigureSelectionUsesRenderedBoundsAndTextIsolation(t *testing.T) {
	media := NewRect(0, 0, 595, 842)
	path := RenderedPathRecord{BBox: NewRect(50, 300, 500, 150)}
	lines := []StyledLine{{Y: 500}, {Y: 250}}
	figures := extractVectorFigures([]RenderedPathRecord{path}, media, lines)
	if len(figures) != 1 || figures[0].BBox != path.BBox || figures[0].Crop != NewRect(48, 298, 504, 154) {
		t.Fatalf("isolated vector figure = %#v", figures)
	}
	for _, candidate := range []RenderedPathRecord{
		{BBox: NewRect(50, 300, 200, 150)},
		{BBox: NewRect(50, 300, 500, 79)},
		{BBox: NewRect(50, 300, 500, 150)},
		{BBox: NewRect(-1, 300, 500, 150)},
	} {
		nearText := []StyledLine{{Y: 500}, {Y: candidate.BBox.Y + candidate.BBox.Height}}
		if got := extractVectorFigures([]RenderedPathRecord{candidate}, media, nearText); len(got) != 0 {
			t.Errorf("unisolated or undersized path accepted: %#v", candidate)
		}
	}
}

func TestCropRegionAndRenderedPageCropRespectPDFCoordinates(t *testing.T) {
	media := NewRect(10, 20, 595, 842)
	crop := NewRect(20, 40, 100, 200)
	if got, ok := CropRegionPoints(media, crop); !ok || got != NewRect(10, 20, 100, 200) {
		t.Fatalf("media-relative crop = %#v, %t", got, ok)
	}
	rendered := image.NewRGBA(image.Rect(0, 0, 595, 842))
	for y := 0; y < 842; y++ {
		for x := 0; x < 595; x++ {
			rendered.SetRGBA(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 12, A: 255})
		}
	}
	pageMedia := NewRect(0, 0, 595, 842)
	pageCrop := NewRect(10, 20, 100, 200)
	cut, ok := cropRenderedPage(rendered, pageMedia, pageCrop)
	if !ok || cut.Bounds().Dx() != 100 || cut.Bounds().Dy() != 200 {
		t.Fatalf("rendered crop = %#v, %t", cut, ok)
	}
	if got := cut.At(0, 0); got != rendered.At(10, 622) {
		t.Fatalf("crop top-left pixel = %#v, want rendered pixel %#v", got, rendered.At(10, 622))
	}
}

func TestRenderedPageCropRoundsTheRegionSizeOnce(t *testing.T) {
	media := NewRect(0, 0, 480, 480)
	crop := NewRect(10.4, 15.4, 50.2, 40.2)
	rendered := image.NewRGBA(image.Rect(0, 0, 1000, 1000))
	cut, ok := cropRenderedPage(rendered, media, crop)
	if !ok || cut.Bounds().Dx() != 105 || cut.Bounds().Dy() != 84 {
		t.Fatalf("fractional rendered crop = %#v, %t; want 105x84", cut, ok)
	}
}

func TestRenderBudgetRejectsHugeAndNonFinitePages(t *testing.T) {
	if !RenderBudgetAllowsPage(NewRect(0, 0, 595, 842)) {
		t.Fatal("ordinary page was rejected")
	}
	if RenderBudgetAllowsPage(NewRect(0, 0, 12_608, 16_806)) {
		t.Fatal("oversized page was accepted")
	}
	if RenderBudgetAllowsPage(NewRect(float32(math.NaN()), 0, 595, 842)) {
		t.Fatal("non-finite page was accepted")
	}
	if !renderBudgetAllowsPageAtDPI(NewRect(0, 0, 595, 842), 72) {
		t.Fatal("ordinary 72 DPI page was rejected")
	}
}

func TestStandalonePageImageFallbackDetection(t *testing.T) {
	if !pageHasOnlyPrintedPageLabel(nil, 0) {
		t.Fatal("empty page was not accepted as a standalone figure candidate")
	}
	if !pageHasOnlyPrintedPageLabel([]StyledLine{{Runs: []StyledRun{{Text: "12"}}}}, 11) {
		t.Fatal("printed page label was not accepted as a standalone figure candidate")
	}
	if pageHasOnlyPrintedPageLabel([]StyledLine{{Runs: []StyledRun{{Text: "Article text"}}}}, 0) {
		t.Fatal("article text was mistaken for a page label")
	}

	blank := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			blank.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	media := NewRect(0, 0, 100, 100)
	pageLabel := []StyledLine{{Runs: []StyledRun{{Text: "1"}}, Size: 10, Left: 45, Right: 55, Y: 5}}
	blank.SetNRGBA(50, 85, color.NRGBA{A: 255})
	if renderedPageHasContentOutsidePrintedPageLabel(blank, media, pageLabel, 0) {
		t.Fatal("printed page label passed standalone figure content detection")
	}
	blank.SetNRGBA(20, 50, color.NRGBA{A: 255})
	if !renderedPageHasContentOutsidePrintedPageLabel(blank, media, pageLabel, 0) {
		t.Fatal("small standalone vector content did not pass detection")
	}
}

func TestPageArtworkIgnoresOuterMarginHairlines(t *testing.T) {
	whitePage := func() *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, 100, 200))
		for y := 0; y < 200; y++ {
			for x := 0; x < 100; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
		return img
	}
	media := NewRect(0, 0, 100, 200)
	dark := color.NRGBA{R: 217, G: 217, B: 217, A: 255}

	bottomHairline := whitePage()
	for x := 10; x < 60; x++ {
		bottomHairline.SetNRGBA(x, 199, dark)
	}
	if renderedPageHasContentOutsidePrintedPageLabel(bottomHairline, media, nil, 9) {
		t.Fatal("bottom-row hairline on textless page counted as artwork")
	}
	label := []StyledLine{{Runs: []StyledRun{{Text: "10"}}, Size: 10, Left: 45, Right: 55, Y: 5}}
	if renderedPageHasContentOutsidePrintedPageLabel(bottomHairline, media, label, 9) {
		t.Fatal("bottom-row hairline with label text counted as artwork")
	}

	for _, edge := range []image.Point{{X: 50, Y: 0}, {X: 0, Y: 100}, {X: 99, Y: 100}, {X: 1, Y: 100}, {X: 50, Y: 198}} {
		img := whitePage()
		img.SetNRGBA(edge.X, edge.Y, dark)
		if renderedPageHasContentOutsidePrintedPageLabel(img, media, nil, 0) {
			t.Fatalf("outer-margin pixel %v counted as artwork", edge)
		}
	}
	for _, interior := range []image.Point{{X: 20, Y: 50}, {X: 2, Y: 100}, {X: 50, Y: 197}} {
		img := whitePage()
		img.SetNRGBA(interior.X, interior.Y, dark)
		if !renderedPageHasContentOutsidePrintedPageLabel(img, media, nil, 0) {
			t.Fatalf("interior artwork pixel %v was not preserved", interior)
		}
	}

	for _, badMedia := range []Rect{
		NewRect(0, 0, 0, 200),
		NewRect(0, 0, -100, 200),
		NewRect(0, 0, 100, 0),
		NewRect(0, 0, 100, -50),
		NewRect(0, 0, float32(math.NaN()), 200),
		NewRect(0, 0, float32(math.Inf(1)), 200),
	} {
		img := whitePage()
		img.SetNRGBA(50, 100, dark)
		if !renderedPageHasContentOutsidePrintedPageLabel(img, badMedia, nil, 0) {
			t.Fatalf("fallback margin rejected interior pixel for media %#v", badMedia)
		}
	}
}

func TestOrangeQuoteRuleUsesNarrowVerticalCandidatesAndThreeRenderedSamples(t *testing.T) {
	candidate := RenderedPathRecord{BBox: NewRect(10, 20, 4, 60)}
	if got := orangeQuoteRuleCandidates([]RenderedPathRecord{candidate}); len(got) != 1 || got[0] != candidate.BBox {
		t.Fatalf("orange rule candidates = %#v", got)
	}
	for _, bbox := range []Rect{NewRect(10, 20, 0.9, 60), NewRect(10, 20, 5.1, 60), NewRect(10, 20, 4, 11), NewRect(10, 20, 5, 14)} {
		if got := orangeQuoteRuleCandidates([]RenderedPathRecord{{BBox: bbox}}); len(got) != 0 {
			t.Errorf("invalid rule dimensions accepted: %#v", bbox)
		}
	}

	media := NewRect(0, 0, 100, 100)
	rendered := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for _, y := range []int{65, 50, 35} {
		rendered.SetNRGBA(12, y, color.NRGBA{R: 240, G: 140, B: 100, A: 255})
	}
	if !renderedHasOrangeQuoteRule(rendered, media, candidate.BBox) {
		t.Fatal("orange samples did not confirm the quote rule")
	}
	rendered.SetNRGBA(12, 50, color.NRGBA{R: 229, G: 115, B: 64, A: 255})
	if renderedHasOrangeQuoteRule(rendered, media, candidate.BBox) {
		t.Fatal("thin non-orange rule was accepted")
	}
}
