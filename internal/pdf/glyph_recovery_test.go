//go:build pdf_oxide_native && cgo

package pdf

import "testing"

func TestCompatibleRecoveredWordKeepsNativeMappedCharacters(t *testing.T) {
	for _, test := range []struct {
		name                string
		original, recovered string
		replacement         bool
		want                bool
	}{
		{name: "replacement glyph with omitted digits", original: "141", recovered: "161418750", replacement: true, want: true},
		{name: "replacement word preserves readable characters", original: "na\uFFFDce", recovered: "nance", replacement: true, want: true},
		{name: "unrelated text is rejected", original: "141", recovered: "987654321", replacement: true, want: false},
		{name: "partial mapping preserves context", original: "nance.yahoo.com", recovered: "finance.yahoo.com", want: true},
		{name: "unrelated word without replacement is rejected", original: "proposal", recovered: "unrelated", want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := compatibleRecoveredWord(test.original, test.recovered, test.replacement); got != test.want {
				t.Fatalf("compatibleRecoveredWord(%q, %q, %t) = %t, want %t", test.original, test.recovered, test.replacement, got, test.want)
			}
		})
	}
}
