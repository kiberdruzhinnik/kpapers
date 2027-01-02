package pdf

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	imagedraw "image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"strconv"
	"strings"

	xdraw "golang.org/x/image/draw"
)

const (
	maxPDFImageCount       = 100
	maxPDFImageDimension   = 20_000
	maxPDFImagePixels      = uint64(8_000_000)
	maxPDFTotalImagePixels = uint64(32_000_000)
	maxPDFInlineImageBytes = 8 * 1024 * 1024
	maxInlineImageWidth    = 1200
	inlineImageJPEGQuality = 80
)

// ReserveImageSlot enforces the document-wide image count limit. A reserved
// slot stays charged even if decoding later fails, matching the extraction
// pipeline's bounded attempt count.
func ReserveImageSlot(budget *ImageBudget) bool {
	if budget == nil || budget.Count >= maxPDFImageCount {
		return false
	}
	budget.Count++
	return true
}

// PDFImageRecord is the image data exposed by the pdf_oxide Go binding.
// Placement is nil when the PDF image has no placement on the page.
type PDFImageRecord struct {
	Width            int
	Height           int
	Format           string
	Colorspace       string
	BitsPerComponent int
	Data             []byte
	Placement        *Rect
}

// RenderedPathRecord carries the stroke-inflated bounds of one vector path.
type RenderedPathRecord struct {
	BBox Rect
}

type vectorFigure struct {
	BBox Rect
	Crop Rect
}

// ImageWithinBudget validates an image's source dimensions and charges its
// decoded pixels against the document-wide image budget.
func ImageWithinBudget(width, height int, budget *ImageBudget) bool {
	if budget == nil || width <= 0 || height <= 0 || width > maxPDFImageDimension || height > maxPDFImageDimension {
		return false
	}
	pixels := uint64(width) * uint64(height)
	if pixels > maxPDFImagePixels || budget.Pixels > maxPDFTotalImagePixels-pixels {
		return false
	}
	budget.Pixels += pixels
	return true
}

// InlineImageWithinBudget charges the HTML for one inline image against the
// document-wide base64 payload limit.
func InlineImageWithinBudget(html string, budget *ImageBudget) bool {
	if budget == nil || len(html) > maxPDFInlineImageBytes-budget.InlineBytes {
		return false
	}
	budget.InlineBytes += len(html)
	return true
}

// OptimizePDFImage decodes an image record, removes the known Skladchik
// banner, composites transparency onto white, and emits a resized baseline
// JPEG data URI. It returns keep=false for the recognized banner.
func OptimizePDFImage(record PDFImageRecord) (uri string, width, height int, keep bool, err error) {
	if record.Width <= 0 || record.Height <= 0 || record.Width > maxPDFImageDimension || record.Height > maxPDFImageDimension || uint64(record.Width)*uint64(record.Height) > maxPDFImagePixels {
		return "", 0, 0, false, errors.New("image dimensions exceed processing limits")
	}
	decoded, err := decodePDFImage(record)
	if err != nil {
		return "", 0, 0, false, err
	}
	if isSkladchikBanner(decoded) {
		return "", 0, 0, false, nil
	}
	uri, width, height, err = OptimizeDecodedImage(decoded)
	return uri, width, height, err == nil, err
}

// OptimizeDecodedImage applies the shared output policy to an already decoded
// image. It uses CatmullRom resizing and Go's baseline JPEG encoder.
func OptimizeDecodedImage(source image.Image) (string, int, int, error) {
	if source == nil {
		return "", 0, 0, errors.New("image is nil")
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 || width > maxPDFImageDimension || height > maxPDFImageDimension || uint64(width)*uint64(height) > maxPDFImagePixels {
		return "", 0, 0, errors.New("image dimensions exceed processing limits")
	}

	rgb := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			pixel := color.NRGBAModel.Convert(source.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			blendWhite := func(channel uint8) uint8 {
				return uint8((uint32(channel)*uint32(pixel.A) + 255*(255-uint32(pixel.A)) + 127) / 255)
			}
			rgb.SetRGBA(x, y, color.RGBA{R: blendWhite(pixel.R), G: blendWhite(pixel.G), B: blendWhite(pixel.B), A: 255})
		}
	}

	outputWidth, outputHeight := width, height
	if width > maxInlineImageWidth {
		outputWidth = maxInlineImageWidth
		outputHeight = max(1, int((uint64(height)*maxInlineImageWidth+uint64(width)/2)/uint64(width)))
		resized := image.NewRGBA(image.Rect(0, 0, outputWidth, outputHeight))
		xdraw.CatmullRom.Scale(resized, resized.Bounds(), rgb, rgb.Bounds(), xdraw.Over, nil)
		rgb = resized
	}

	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, rgb, &jpeg.Options{Quality: inlineImageJPEGQuality}); err != nil {
		return "", 0, 0, fmt.Errorf("JPEG encoding failed: %w", err)
	}
	uri := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
	return uri, outputWidth, outputHeight, nil
}

func decodePDFImage(record PDFImageRecord) (image.Image, error) {
	if len(record.Data) == 0 {
		return nil, errors.New("image data is empty")
	}
	format := strings.ToLower(strings.TrimSpace(record.Format))
	switch format {
	case "jpeg", "jpg", "jpe":
		decoded, err := jpeg.Decode(bytes.NewReader(record.Data))
		if err != nil {
			return nil, fmt.Errorf("JPEG image decoding failed: %w", err)
		}
		return requireImageDimensions(decoded, record.Width, record.Height)
	case "png":
		decoded, err := png.Decode(bytes.NewReader(record.Data))
		if err != nil {
			return nil, fmt.Errorf("PNG image decoding failed: %w", err)
		}
		return requireImageDimensions(decoded, record.Width, record.Height)
	}

	if record.BitsPerComponent != 8 {
		return nil, fmt.Errorf("unsupported raw image component depth %d", record.BitsPerComponent)
	}
	channels := 0
	switch strings.ToLower(strings.ReplaceAll(record.Colorspace, " ", "")) {
	case "gray", "grey", "devicegray", "devicegrey":
		channels = 1
	case "rgb", "devicergb":
		channels = 3
	case "cmyk", "devicecmyk":
		channels = 4
	default:
		return nil, fmt.Errorf("unsupported raw image colorspace %q", record.Colorspace)
	}
	need := uint64(record.Width) * uint64(record.Height) * uint64(channels)
	if need > uint64(len(record.Data)) {
		return nil, fmt.Errorf("raw image data is short: need %d bytes, have %d", need, len(record.Data))
	}
	decoded := image.NewRGBA(image.Rect(0, 0, record.Width, record.Height))
	for index := 0; index < record.Width*record.Height; index++ {
		var r, g, b uint8
		switch channels {
		case 1:
			r = record.Data[index]
			g, b = r, r
		case 3:
			offset := index * channels
			r, g, b = record.Data[offset], record.Data[offset+1], record.Data[offset+2]
		case 4:
			offset := index * channels
			c, m, y, k := uint32(record.Data[offset]), uint32(record.Data[offset+1]), uint32(record.Data[offset+2]), uint32(record.Data[offset+3])
			r = uint8(((255-c)*(255-k) + 127) / 255)
			g = uint8(((255-m)*(255-k) + 127) / 255)
			b = uint8(((255-y)*(255-k) + 127) / 255)
		}
		x, y := index%record.Width, index/record.Width
		decoded.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
	}
	return decoded, nil
}

func requireImageDimensions(decoded image.Image, width, height int) (image.Image, error) {
	if decoded.Bounds().Dx() != width || decoded.Bounds().Dy() != height {
		return nil, fmt.Errorf("decoded image dimensions are %dx%d, record says %dx%d", decoded.Bounds().Dx(), decoded.Bounds().Dy(), width, height)
	}
	return decoded, nil
}

func isSkladchikBanner(source image.Image) bool {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width < 400 || height < 30 || width < height*8 {
		return false
	}
	markWidth := max(width/6, 1)
	var orangeWordmark uint64
	var markColors [7]uint64
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel := color.NRGBAModel.Convert(source.At(x, y)).(color.NRGBA)
			red, green, blue := pixel.R, pixel.G, pixel.B
			if red > 170 && green >= 45 && green <= 175 && blue < 60 {
				orangeWordmark++
			}
			if x-bounds.Min.X >= markWidth {
				continue
			}
			bucket := -1
			switch {
			case red > 150 && green < 100 && blue < 100:
				bucket = 0
			case red > 170 && green >= 80 && green <= 170 && blue < 70:
				bucket = 1
			case red > 150 && green > 140 && blue < 90:
				bucket = 2
			case red < 100 && green > 120 && blue < 130:
				bucket = 3
			case red < 100 && green > 120 && blue > 120:
				bucket = 4
			case red < 100 && green < 130 && blue > 140:
				bucket = 5
			case red > 120 && green < 100 && blue > 120:
				bucket = 6
			}
			if bucket >= 0 {
				markColors[bucket]++
			}
		}
	}
	pixelCount := uint64(width) * uint64(height)
	markPixelCount := uint64(markWidth) * uint64(height)
	distinctMarkColors := 0
	for _, count := range markColors {
		if count > markPixelCount/100 {
			distinctMarkColors++
		}
	}
	return orangeWordmark*100/pixelCount > 20 && distinctMarkColors >= 4
}

func inlineJPEGImageHTML(dataURI string, width, height int) (string, bool) {
	if width <= 0 || width > maxInlineImageWidth || height <= 0 || height > maxPDFImageDimension {
		return "", false
	}
	markup := fmt.Sprintf("<img src=\"%s\" alt=\"\" width=\"%d\" height=\"%d\" style=\"max-width:100%%;height:auto\">", dataURI, width, height)
	return markup, isSafeInlineJPEGImageMarkup(markup)
}

func isSafeInlineJPEGImageMarkup(markup string) bool {
	attributes, found := strings.CutPrefix(markup, "<img src=\"data:image/jpeg;base64,")
	if !found {
		return false
	}
	encoded, attributes, found := strings.Cut(attributes, "\" alt=\"\" width=\"")
	if !found {
		return false
	}
	if _, err := base64.StdEncoding.DecodeString(encoded); err != nil {
		return false
	}
	widthText, attributes, found := strings.Cut(attributes, "\" height=\"")
	if !found || !allDecimalDigits(widthText) {
		return false
	}
	heightText, style, found := strings.Cut(attributes, "\" style=\"")
	if !found || !allDecimalDigits(heightText) || style != "max-width:100%;height:auto\">" {
		return false
	}
	width, widthErr := strconv.Atoi(widthText)
	height, heightErr := strconv.Atoi(heightText)
	return widthErr == nil && heightErr == nil && width > 0 && width <= maxInlineImageWidth && height > 0 && height <= maxPDFImageDimension
}

func allDecimalDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func processPDFImageRecords(records []PDFImageRecord, budget *ImageBudget) []PositionedImage {
	positioned := make([]PositionedImage, 0, len(records))
	for _, record := range records {
		if !ReserveImageSlot(budget) {
			break
		}
		if !ImageWithinBudget(record.Width, record.Height, budget) {
			continue
		}
		uri, width, height, keep, err := OptimizePDFImage(record)
		if err != nil || !keep {
			continue
		}
		markup, safe := inlineJPEGImageHTML(uri, width, height)
		if !safe || !InlineImageWithinBudget(markup, budget) {
			continue
		}
		var y *float32
		if record.Placement != nil {
			center := record.Placement.Y + record.Placement.Height/2
			y = &center
		}
		positioned = append(positioned, PositionedImage{Y: y, HTML: markup})
	}
	return positioned
}

func extractVectorFigures(paths []RenderedPathRecord, media Rect, lines []StyledLine) []vectorFigure {
	pageWidth := media.Width
	if pageWidth <= 0 || !finiteFloat32(media.X) || !finiteFloat32(media.Y) || !finiteFloat32(media.Width) || !finiteFloat32(media.Height) {
		return nil
	}
	figures := make([]vectorFigure, 0)
	for _, path := range paths {
		bbox := path.BBox
		if !finiteFloat32(bbox.X) || !finiteFloat32(bbox.Y) || !finiteFloat32(bbox.Width) || !finiteFloat32(bbox.Height) ||
			bbox.Width < pageWidth*0.45 || bbox.Height < 80 || bbox.Width*bbox.Height < 10_000 ||
			bbox.X < media.X || bbox.Y < media.Y || bbox.Right() > media.Right() || bbox.Bottom() > media.Bottom() {
			continue
		}
		var nearestLineAbove, nearestLineBelow *float32
		for index := range lines {
			lineY := lines[index].Y
			if lineY >= bbox.Bottom() && (nearestLineAbove == nil || lineY < *nearestLineAbove) {
				nearestLineAbove = &lineY
			}
			if lineY <= bbox.Y && (nearestLineBelow == nil || lineY > *nearestLineBelow) {
				nearestLineBelow = &lineY
			}
		}
		if nearestLineAbove == nil || nearestLineBelow == nil || *nearestLineAbove-bbox.Bottom() < 2 || bbox.Y-*nearestLineBelow < 2 {
			continue
		}
		left := max(bbox.X-2, media.X)
		bottom := max(bbox.Y-2, media.Y)
		right := min(bbox.Right()+2, media.Right())
		top := min(bbox.Bottom()+2, media.Bottom())
		figures = append(figures, vectorFigure{
			BBox: bbox,
			Crop: NewRect(left, bottom, right-left, top-bottom),
		})
	}
	return figures
}

func orangeQuoteRuleCandidates(paths []RenderedPathRecord) []Rect {
	candidates := make([]Rect, 0)
	for _, path := range paths {
		bbox := path.BBox
		if finiteFloat32(bbox.Width) && finiteFloat32(bbox.Height) && bbox.Width >= 1 && bbox.Width <= 5 && bbox.Height >= 12 && bbox.Height >= bbox.Width*3 {
			candidates = append(candidates, bbox)
		}
	}
	return candidates
}

func renderedHasOrangeQuoteRule(rendered image.Image, media, bbox Rect) bool {
	if rendered == nil || !finiteFloat32(bbox.X) || !finiteFloat32(bbox.Y) || !finiteFloat32(bbox.Width) || !finiteFloat32(bbox.Height) || bbox.Width <= 0 || bbox.Height <= 0 {
		return false
	}
	x := bbox.X + bbox.Width/2
	for _, fraction := range []float32{0.25, 0.5, 0.75} {
		y := bbox.Y + bbox.Height*fraction
		pixelX, pixelY, ok := pagePointToPixel(rendered.Bounds(), media, x, y)
		if !ok {
			return false
		}
		red, green, blue, _ := color.NRGBAModel.Convert(rendered.At(pixelX, pixelY)).RGBA()
		if !isOrangeRuleColor(uint8(red>>8), uint8(green>>8), uint8(blue>>8)) {
			return false
		}
	}
	return true
}

func isOrangeRuleColor(red, green, blue uint8) bool {
	return red >= 230 && green >= 115 && green <= 191 && blue >= 64 && blue <= 165
}

func pagePointToPixel(bounds image.Rectangle, media Rect, x, y float32) (int, int, bool) {
	if bounds.Empty() || !finiteFloat32(media.X) || !finiteFloat32(media.Y) || !finiteFloat32(media.Width) || !finiteFloat32(media.Height) || media.Width <= 0 || media.Height <= 0 {
		return 0, 0, false
	}
	if x < media.X || x > media.Right() || y < media.Y || y > media.Bottom() {
		return 0, 0, false
	}
	pixelX := bounds.Min.X + int(math.Round(float64((x-media.X)/media.Width)*float64(bounds.Dx())))
	pixelY := bounds.Min.Y + int(math.Round(float64((media.Bottom()-y)/media.Height)*float64(bounds.Dy())))
	pixelX = min(max(pixelX, bounds.Min.X), bounds.Max.X-1)
	pixelY = min(max(pixelY, bounds.Min.Y), bounds.Max.Y-1)
	return pixelX, pixelY, true
}

// RenderBudgetAllowsPage bounds the full-page PNG allocation at the vector
// figure render DPI before calling pdf_oxide.
func RenderBudgetAllowsPage(media Rect) bool {
	return renderBudgetAllowsPageAtDPI(media, 150)
}

func pageHasOnlyPrintedPageLabel(lines []StyledLine, pageIndex int) bool {
	expected := stringInt(pageIndex + 1)
	for _, line := range lines {
		text := strings.TrimSpace(line.Text())
		if text != "" && text != expected {
			return false
		}
	}
	return true
}

func standaloneArtworkMarginPixels(pageExtent, mediaExtent float32) int {
	if !finiteFloat32(mediaExtent) || mediaExtent <= 0 || !finiteFloat32(pageExtent) || pageExtent <= 0 {
		return 1
	}
	return max(int(math.Ceil(2*float64(pageExtent)/float64(mediaExtent))), 1)
}

func renderedPageHasContentOutsidePrintedPageLabel(rendered image.Image, media Rect, lines []StyledLine, pageIndex int) bool {
	if rendered == nil || rendered.Bounds().Empty() {
		return false
	}
	bounds := rendered.Bounds()
	marginX := standaloneArtworkMarginPixels(float32(bounds.Dx()), media.Width)
	marginY := standaloneArtworkMarginPixels(float32(bounds.Dy()), media.Height)
	label := stringInt(pageIndex + 1)
	labelMasks := make([]image.Rectangle, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line.Text()) != label || !finiteFloat32(line.Left) || !finiteFloat32(line.Right) || !finiteFloat32(line.Y) || !finiteFloat32(line.Size) {
			continue
		}
		fontSize := max(line.Size, 1)
		xMargin := max(fontSize, 4)
		yMargin := max(fontSize*2, 6)
		left := max(line.Left-xMargin, media.X)
		right := min(line.Right+xMargin, media.Right())
		bottom := max(line.Y-yMargin, media.Y)
		top := min(line.Y+fontSize+yMargin, media.Bottom())
		if right <= left || top <= bottom {
			continue
		}
		leftPixel, topPixel, leftOK := pagePointToPixel(bounds, media, left, top)
		rightPixel, bottomPixel, rightOK := pagePointToPixel(bounds, media, right, bottom)
		if leftOK && rightOK {
			labelMasks = append(labelMasks, image.Rect(leftPixel, topPixel, rightPixel+1, bottomPixel+1))
		}
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			insideLabel := false
			for _, mask := range labelMasks {
				if image.Pt(x, y).In(mask) {
					insideLabel = true
					break
				}
			}
			if insideLabel {
				continue
			}
			if x-bounds.Min.X < marginX || bounds.Max.X-1-x < marginX || y-bounds.Min.Y < marginY || bounds.Max.Y-1-y < marginY {
				continue
			}
			pixel := color.NRGBAModel.Convert(rendered.At(x, y)).(color.NRGBA)
			if pixel.A > 16 && (pixel.R < 250 || pixel.G < 250 || pixel.B < 250) {
				return true
			}
		}
	}
	return false
}

func renderBudgetAllowsPageAtDPI(media Rect, dpi int) bool {
	if !finiteFloat32(media.X) || !finiteFloat32(media.Y) || !finiteFloat32(media.Width) || !finiteFloat32(media.Height) || media.Width <= 0 || media.Height <= 0 {
		return false
	}
	if dpi <= 0 {
		return false
	}
	width := math.Ceil(float64(media.Width) * float64(dpi) / 72)
	height := math.Ceil(float64(media.Height) * float64(dpi) / 72)
	return width > 0 && height > 0 && width*height <= 4_000_000
}

// CropRegionPoints converts a page-space crop to media-box-relative points.
func CropRegionPoints(media, crop Rect) (Rect, bool) {
	if !finiteFloat32(media.X) || !finiteFloat32(media.Y) || !finiteFloat32(crop.X) || !finiteFloat32(crop.Y) ||
		!finiteFloat32(media.Width) || !finiteFloat32(media.Height) || !finiteFloat32(crop.Width) || !finiteFloat32(crop.Height) ||
		media.Width <= 0 || media.Height <= 0 || crop.Width <= 0 || crop.Height <= 0 {
		return Rect{}, false
	}
	return NewRect(crop.X-media.X, crop.Y-media.Y, crop.Width, crop.Height), true
}

func cropRenderedPage(rendered image.Image, media, crop Rect) (image.Image, bool) {
	if rendered == nil || media.Width <= 0 || media.Height <= 0 {
		return nil, false
	}
	relative, ok := CropRegionPoints(media, crop)
	if !ok {
		return nil, false
	}
	pageBounds := rendered.Bounds()
	if pageBounds.Empty() {
		return nil, false
	}
	scaleX := float64(pageBounds.Dx()) / float64(media.Width)
	scaleY := float64(pageBounds.Dy()) / float64(media.Height)
	x0 := pageBounds.Min.X + int(math.Round(float64(relative.X)*scaleX))
	x1 := x0 + int(math.Round(float64(relative.Width)*scaleX))
	// PDF page-space Y increases upward; rendered PNG rows increase downward.
	y0 := pageBounds.Min.Y + int(math.Round(float64(media.Height-relative.Bottom())*scaleY))
	y1 := y0 + int(math.Round(float64(relative.Height)*scaleY))
	region := image.Rect(x0, y0, x1, y1).Intersect(pageBounds)
	if region.Empty() || uint64(region.Dx())*uint64(region.Dy()) > 4_000_000 {
		return nil, false
	}
	result := image.NewRGBA(image.Rect(0, 0, region.Dx(), region.Dy()))
	imagedraw.Draw(result, result.Bounds(), rendered, region.Min, imagedraw.Src)
	return result, true
}

func finiteFloat32(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}
