package pdf

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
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
	if !ImageWithinBudget(2000, 2000, budget) || budget.Pixels != maxPDFTotalImagePixels {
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
	decoded, err := image.Decode(bytes.NewReader(encoded))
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
	} {
		if isSafeInlineJPEGImageMarkup(invalid) {
			t.Errorf("unsafe image markup accepted: %s", invalid)
		}
	}
}
