package domain

import (
	"testing"

	"golang.org/x/text/encoding/charmap"
)

// Corpus case nl-cr (#40): classic Mac sheets use a lone CR per line.
func TestParseCueCROnlyLineEndings(t *testing.T) {
	sheet, err := ParseCue([]byte("PERFORMER \"A\"\rTITLE \"B\"\rFILE \"x.flac\" WAVE\r  TRACK 01 AUDIO\r    INDEX 01 00:00:00\r  TRACK 02 AUDIO\r    INDEX 01 00:03:00\r"))
	if err != nil {
		t.Fatal(err)
	}
	if sheet.File != "x.flac" || len(sheet.Tracks) != 2 || sheet.Performer != "A" {
		t.Fatalf("sheet=%+v", sheet)
	}
}

// Corpus case enc-iso-8859-1 (#40): "Canção" is E7 E3, a valid Shift-JIS pair.
func TestDecodeCueLatinAccentPairIsNotShiftJIS(t *testing.T) {
	raw, err := charmap.ISO8859_1.NewEncoder().Bytes([]byte("TITLE \"Canção\"\nTITLE \"Oração\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	decoded, enc := DecodeCueBytes(raw)
	if enc != "windows-1252" || string(decoded) != "TITLE \"Canção\"\nTITLE \"Oração\"\n" {
		t.Fatalf("enc=%s decoded=%q", enc, decoded)
	}
}
