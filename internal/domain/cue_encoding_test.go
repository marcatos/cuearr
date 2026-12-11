package domain

import "testing"

func TestDecodeCueBytesStripsUTF8BOM(t *testing.T) {
	text, label := DecodeCueBytes(append([]byte{0xEF, 0xBB, 0xBF}, []byte("TITLE \"Café\"\n")...))
	if label != "utf-8-bom" || string(text) != "TITLE \"Café\"\n" {
		t.Fatalf("label=%s text=%q", label, text)
	}
	sheet, err := ParseCue(append([]byte{0xEF, 0xBB, 0xBF}, []byte("TITLE \"Café\"\n")...))
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Title != "Café" {
		t.Fatalf("title=%q", sheet.Title)
	}
}

func TestDecodeCueBytesReadsWindows1252(t *testing.T) {
	raw := []byte("TITLE \"Caf\xe9\"\n")
	text, label := DecodeCueBytes(raw)
	if label != "windows-1252" || string(text) != "TITLE \"Café\"\n" {
		t.Fatalf("label=%s text=%q", label, text)
	}
}

func TestDecodeCueBytesReadsShiftJIS(t *testing.T) {
	// 東京 in Shift-JIS.
	raw := []byte("TITLE \"\x93\x8c\x8b\x9e\"\n")
	text, label := DecodeCueBytes(raw)
	if label != "shift-jis" || string(text) != "TITLE \"東京\"\n" {
		t.Fatalf("label=%s text=%q", label, text)
	}
}

func TestDecodeCueBytesKeepsUTF8(t *testing.T) {
	raw := []byte("TITLE \"東京\"\n")
	text, label := DecodeCueBytes(raw)
	if label != "utf-8" || string(text) != string(raw) {
		t.Fatalf("label=%s text=%q", label, text)
	}
}
