package domain

import (
	"bytes"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
)

// DecodeCueBytes returns UTF-8 cue text. A leading UTF-8 BOM is removed.
// Invalid UTF-8 is read as Shift-JIS when the bytes contain Shift-JIS pairs,
// and as Windows-1252 otherwise.
func DecodeCueBytes(data []byte) ([]byte, string) {
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		return data[3:], "utf-8-bom"
	}
	if utf8.Valid(data) {
		return data, "utf-8"
	}
	if looksLikeShiftJIS(data) {
		if decoded, err := japanese.ShiftJIS.NewDecoder().Bytes(data); err == nil && utf8.Valid(decoded) {
			return decoded, "shift-jis"
		}
	}
	if decoded, err := charmap.Windows1252.NewDecoder().Bytes(data); err == nil && utf8.Valid(decoded) {
		return decoded, "windows-1252"
	}
	return data, "unknown"
}

func looksLikeShiftJIS(data []byte) bool {
	pairs := 0
	for i := 0; i < len(data); i++ {
		b := data[i]
		if b < 0x80 {
			continue
		}
		if !isShiftJISLead(b) || i+1 >= len(data) || !isShiftJISTrail(data[i+1]) {
			return false
		}
		pairs++
		i++
	}
	return pairs > 0
}

func isShiftJISLead(b byte) bool {
	return (b >= 0x81 && b <= 0x9F) || (b >= 0xE0 && b <= 0xFC)
}

func isShiftJISTrail(b byte) bool {
	return (b >= 0x40 && b <= 0x7E) || (b >= 0x80 && b <= 0xFC)
}
