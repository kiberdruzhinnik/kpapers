package pdf

import (
	"encoding/json"
	"strings"
)

type structuredFontStylePage struct {
	Regions []struct {
		Spans []structuredFontSpan `json:"spans"`
	} `json:"regions"`
	Elements []struct {
		Style structuredFontStyle `json:"style"`
	} `json:"elements"`
}

type structuredFontSpan struct {
	FontName   string              `json:"font_name"`
	FontFamily string              `json:"font_family"`
	FontWeight json.RawMessage     `json:"font_weight"`
	Bold       bool                `json:"bold"`
	IsBold     bool                `json:"is_bold"`
	Italic     bool                `json:"italic"`
	IsItalic   bool                `json:"is_italic"`
	Style      structuredFontStyle `json:"style"`
}

type structuredFontStyle struct {
	FontFamily string `json:"font_family"`
	Bold       bool   `json:"bold"`
	Italic     bool   `json:"italic"`
}

func parseStructuredFontStyles(encoded string) (map[string]FontStyle, error) {
	var page structuredFontStylePage
	if err := json.Unmarshal([]byte(encoded), &page); err != nil {
		return nil, err
	}
	styles := make(map[string]FontStyle)
	add := func(font string, style FontStyle) {
		if font == "" {
			return
		}
		current := styles[font]
		current.Bold = current.Bold || style.Bold
		current.Italic = current.Italic || style.Italic
		styles[font] = current
	}
	for _, region := range page.Regions {
		for _, span := range region.Spans {
			font := span.FontName
			if font == "" {
				font = span.FontFamily
			}
			if font == "" {
				font = span.Style.FontFamily
			}
			add(font, FontStyle{
				Bold:   span.Bold || span.IsBold || span.Style.Bold || fontWeightIsBold(span.FontWeight),
				Italic: span.Italic || span.IsItalic || span.Style.Italic,
			})
		}
	}
	for _, element := range page.Elements {
		add(element.Style.FontFamily, FontStyle{Bold: element.Style.Bold, Italic: element.Style.Italic})
	}
	return styles, nil
}

func fontWeightIsBold(encoded json.RawMessage) bool {
	if len(encoded) == 0 {
		return false
	}
	var numeric float64
	if err := json.Unmarshal(encoded, &numeric); err == nil {
		return numeric >= float64(FontWeightSemiBold)
	}
	var weight string
	if err := json.Unmarshal(encoded, &weight); err != nil {
		return false
	}
	switch strings.ToLower(strings.ReplaceAll(weight, "_", "")) {
	case "semibold", "bold", "extrabold", "black":
		return true
	default:
		return false
	}
}
