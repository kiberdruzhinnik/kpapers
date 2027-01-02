//go:build pdf_oxide_native && cgo

package pdf

import (
	"os"
	"strings"
	"testing"
)

func TestSkladchikChromeEndToEndPublication(t *testing.T) {
	const khristianeTitle = "Христиане разных версий выбирают между бомбой для Ирана и серебряной пулей для дона Хуана"
	cases := []struct {
		name            string
		path            string
		filename        string
		title           string
		lead            string
		endingMarkdown  string
		forbidAnyImgTag bool
	}{
		{
			name:           "20270101",
			path:           "testdata/skladchik-chrome/20270101-vasiliy.pdf",
			filename:       "20270101 Василий из колена Данова гордо побеждает Россию на рассвете жатвы [skladchik.org].pdf",
			title:          "Василий из колена Данова гордо побеждает Россию на рассвете жатвы",
			lead:           "Пятница, ув. друзья.",
			endingMarkdown: "чем в любой книжке.",
		},
		{
			name:            "20270102",
			path:            "testdata/skladchik-chrome/20270102-khristiane.pdf",
			filename:        "20270102 " + khristianeTitle + "[skladchik.org].pdf",
			title:           khristianeTitle,
			lead:            "Суббота, ув. друзья.",
			endingMarkdown:  "Итак по плодам их узна́ете их_».",
			forbidAnyImgTag: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			content, err := os.ReadFile(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			extracted, classification, err := ProcessPDF(tc.filename, content, 25*1024*1024, OutputPublication)
			if err != nil {
				t.Fatal(err)
			}
			if classification != "publish" {
				t.Fatalf("classification = %q, want publish", classification)
			}
			for _, text := range []string{extracted.FullText, extracted.HTML, extracted.Markdown} {
				for _, banned := range []string{"Этот курс приобретен", "sklad.ch/8tG7BCV", "01 янв 08:30", "02 янв 08:30", "Ты еще не в Клубе"} {
					if strings.Contains(text, banned) {
						t.Fatalf("banned fragment %q survived in output", banned)
					}
				}
			}
			if !strings.HasPrefix(extracted.HTML, "<h2>") {
				t.Fatalf("HTML does not start with an h2 heading: %q", extracted.HTML[:200])
			}
			closeHeading := strings.Index(extracted.HTML, "</h2>")
			if closeHeading < 0 {
				t.Fatal("HTML has unclosed first h2 heading")
			}
			firstHeading := extracted.HTML[:closeHeading]
			if !strings.Contains(firstHeading, tc.title) {
				t.Fatalf("first h2 heading does not contain expected title %q: %q", tc.title, firstHeading)
			}
			if strings.Contains(firstHeading, "<h3") || strings.Contains(extracted.HTML, "<h3>"+tc.title) || strings.Contains(strings.ToLower(extracted.HTML), "skladchik.org") {
				t.Fatalf("title was demoted or provider tag survived: %q", extracted.HTML[:300])
			}
			titleEnd := closeHeading + len("</h2>")
			if leadAt := strings.Index(extracted.HTML[titleEnd:], tc.lead); leadAt < 0 {
				t.Fatalf("opening lead %q does not follow title heading: %q", tc.lead, extracted.HTML[titleEnd:min(titleEnd+400, len(extracted.HTML))])
			}
			if tc.forbidAnyImgTag && (strings.Contains(extracted.HTML, "<img") || strings.Contains(extracted.Markdown, "<img")) {
				t.Fatal("unexpected <img> tag in output")
			}
			if !strings.HasSuffix(strings.TrimSpace(extracted.Markdown), tc.endingMarkdown) {
				t.Fatalf("Markdown does not end with expected article ending %q: %q", tc.endingMarkdown, extracted.Markdown[max(0, len(extracted.Markdown)-160):])
			}
		})
	}
}
