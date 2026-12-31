package domain

import (
	"strings"
)

// PercentEncodeNonAlpha percent-encodes every byte except ASCII letters and
// digits, using uppercase hexadecimal escapes.
func PercentEncodeNonAlpha(value string) string {
	const hex = "0123456789ABCDEF"
	var out strings.Builder
	out.Grow(len(value))
	for i := 0; i < len(value); i++ {
		b := value[i]
		if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') {
			out.WriteByte(b)
			continue
		}
		out.WriteByte('%')
		out.WriteByte(hex[b>>4])
		out.WriteByte(hex[b&0x0f])
	}
	return out.String()
}

// PercentDecodeLossy decodes valid percent escapes without treating plus as a
// space, then replaces invalid UTF-8 sequences with U+FFFD.
func PercentDecodeLossy(value string) string {
	decoded := make([]byte, 0, len(value))
	for i := 0; i < len(value); i++ {
		if value[i] == '%' && i+2 < len(value) {
			hi, okHi := fromHex(value[i+1])
			lo, okLo := fromHex(value[i+2])
			if okHi && okLo {
				decoded = append(decoded, hi<<4|lo)
				i += 2
				continue
			}
		}
		decoded = append(decoded, value[i])
	}
	return strings.ToValidUTF8(string(decoded), "\uFFFD")
}

func fromHex(b byte) (byte, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	default:
		return 0, false
	}
}
