package domain

import (
	"bytes"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
)

// DecodeCueBytes returns UTF-8 cue text. A leading UTF-8 BOM is removed.
// UTF-16 with a byte order mark (EAC and foobar2000 "Unicode" sheets) is
// converted to UTF-8. Invalid UTF-8 is read as Shift-JIS when the bytes
// contain Shift-JIS pairs, and as Windows-1252 otherwise.
func DecodeCueBytes(data []byte) ([]byte, string) {
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		return data[3:], "utf-8-bom"
	}
	if bytes.HasPrefix(data, []byte{0xFF, 0xFE}) {
		return decodeUTF16(data[2:], false), "utf-16le-bom"
	}
	if bytes.HasPrefix(data, []byte{0xFE, 0xFF}) {
		return decodeUTF16(data[2:], true), "utf-16be-bom"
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

// looksLikeShiftJIS needs every high byte to form a lead/trail pair and, on
// top of that, Japanese-looking text: kana in the decoded sheet, or two pairs
// in a row. Latin-1/Windows-1252 accents such as "ção" (E7 E3) also form
// valid pairs but stand alone between ASCII letters.
func looksLikeShiftJIS(data []byte) bool {
	pairs, run, longest := 0, 0, 0
	for i := 0; i < len(data); i++ {
		b := data[i]
		if b < 0x80 {
			run = 0
			continue
		}
		if !isShiftJISLead(b) || i+1 >= len(data) || !isShiftJISTrail(data[i+1]) {
			return false
		}
		pairs++
		run++
		if run > longest {
			longest = run
		}
		i++
	}
	if pairs == 0 {
		return false
	}
	if longest >= 2 {
		return true
	}
	decoded, err := japanese.ShiftJIS.NewDecoder().Bytes(data)
	if err != nil {
		return false
	}
	for _, r := range string(decoded) {
		if (r >= 0x3040 && r <= 0x30FF) || (r >= 0xFF66 && r <= 0xFF9D) {
			return true
		}
	}
	return false
}

func isShiftJISLead(b byte) bool {
	return (b >= 0x81 && b <= 0x9F) || (b >= 0xE0 && b <= 0xFC)
}

func isShiftJISTrail(b byte) bool {
	return (b >= 0x40 && b <= 0x7E) || (b >= 0x80 && b <= 0xFC)
}

// decodeUTF16 converts UTF-16 code units to UTF-8. A trailing odd byte is
// dropped; unpaired surrogates become U+FFFD.
func decodeUTF16(data []byte, bigEndian bool) []byte {
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		if bigEndian {
			units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
		} else {
			units = append(units, uint16(data[i+1])<<8|uint16(data[i]))
		}
	}
	out := make([]byte, 0, len(units))
	for _, r := range utf16.Decode(units) {
		out = utf8.AppendRune(out, r)
	}
	return out
}
