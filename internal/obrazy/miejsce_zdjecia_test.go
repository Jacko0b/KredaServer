// Testy szukania miejsca zdjęcia w plikach złożonych z bloków: gdzie może leżeć EXIF, jaki ma zapis i co nim nie jest.

package obrazy

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

const obrot = 0x0112 // zwykłe pole EXIF

// exif składa główny katalog z podanymi polami, odsunięty od nagłówka o podaną liczbę bajtów.
func exif(liczby binary.AppendByteOrder, odstep int, pola ...uint16) []byte {
	b := []byte("II*\x00")
	if liczby == binary.AppendByteOrder(binary.BigEndian) {
		b = []byte("MM\x00*")
	}
	b = liczby.AppendUint32(b, uint32(8+odstep)) //nolint:gosec // małe liczby z testu
	b = append(b, make([]byte, odstep)...)
	b = liczby.AppendUint16(b, uint16(len(pola))) //nolint:gosec // jak wyżej
	for _, pole := range pola {
		b = append(liczby.AppendUint16(b, pole), make([]byte, dlugoscWpisu-2)...)
	}
	return b
}

func segmentJPEG(znacznik byte, tresc []byte) []byte {
	b := binary.BigEndian.AppendUint16([]byte{0xFF, znacznik}, uint16(len(tresc)+2)) //nolint:gosec // krótka treść z testu
	return append(b, tresc...)
}

func blokPNG(typ string, tresc []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(tresc))) //nolint:gosec // krótka treść z testu
	return append(append(append(b, typ...), tresc...), "suma"...)
}

func blokWebP(typ string, tresc []byte) []byte {
	b := binary.LittleEndian.AppendUint32([]byte(typ), uint32(len(tresc))) //nolint:gosec // krótka treść z testu
	return append(append(b, tresc...), make([]byte, len(tresc)%2)...)
}

func TestMiejsceZdjecia(t *testing.T) {
	zGPS := exif(binary.LittleEndian, 0, obrot, znacznikGPS)
	bezGPS := exif(binary.BigEndian, 0, obrot)
	app1 := func(tresc []byte) []byte { return segmentJPEG(0xE1, append([]byte("Exif\x00\x00"), tresc...)) }
	jpeg := func(czesci ...[]byte) []byte { return bytes.Join(append([][]byte{{0xFF, 0xD8}}, czesci...), nil) }
	png := func(czesci ...[]byte) []byte { return append(make([]byte, 8), bytes.Join(czesci, nil)...) }
	webp := func(czesci ...[]byte) []byte { return append(make([]byte, 12), bytes.Join(czesci, nil)...) }
	daneObrazu := []byte{1, 0xFF, 0x00, 2, 0xFF, 0xD0, 3, 0xFF, 0xD9}
	xmp := `<x:xmpmeta exif:GPSLatitude="52,13.8N" exif:GPSLongitude="21,0.6E"/>`

	for nazwa, p := range map[string]struct {
		format string
		plik   []byte
		chce   bool
	}{
		"JPEG":                          {"jpeg", jpeg(app1(zGPS)), true},
		"JPEG z samym obrotem":          {"jpeg", jpeg(app1(bezGPS)), false},
		"JPEG za innym segmentem":       {"jpeg", jpeg(segmentJPEG(0xE0, []byte("JFIF")), []byte{0xFF}, app1(zGPS)), true},
		"drugi obraz w pliku JPEG":      {"jpeg", jpeg(app1(bezGPS), segmentJPEG(0xDA, nil), daneObrazu, jpeg(app1(zGPS))), true},
		"GPS w zwykłej treści JPEG":     {"jpeg", jpeg(segmentJPEG(0xFE, append([]byte{0xFF, 0xE1, 0, 99}, zGPS...))), false},
		"uszkodzony EXIF przed dobrym":  {"jpeg", jpeg(app1(zGPS[:9]), app1(zGPS)), true},
		"segment o zerowej długości":    {"jpeg", jpeg([]byte{0xFF, 0xE1, 0, 0}, app1(zGPS)), true},
		"odległy katalog":               {"png", png(blokPNG("eXIf", exif(binary.BigEndian, 5000, znacznikGPS))), true},
		"PNG za danymi obrazu":          {"png", png(blokPNG("IDAT", daneObrazu), blokPNG("eXIf", zGPS)), true},
		"PNG bez GPS":                   {"png", png(blokPNG("eXIf", bezGPS), blokPNG("IDAT", zGPS)), false},
		"WebP po nieparzystym bloku":    {"webp", webp(blokWebP("VP8 ", []byte{1}), blokWebP("EXIF", zGPS)), true},
		"WebP z przedrostkiem":          {"webp", webp(blokWebP("EXIF", append([]byte("Exif\x00\x00"), zGPS...))), true},
		"WebP bez GPS":                  {"webp", webp(blokWebP("EXIF", bezGPS)), false},
		"XMP":                           {"gif", []byte("GIF89a" + xmp), true},
		"XMP na granicy okna czytania":  {"gif", []byte(strings.Repeat("x", buforCzytania-20) + xmp), true},
		"XMP w dalszym oknie":           {"gif", []byte(strings.Repeat("x", 3*buforCzytania) + xmp), true},
		"nic":                           {"gif", []byte("GIF89a"), false},
		"blok dłuższy niż reszta pliku": {"png", png(blokPNG("IDAT", daneObrazu)[:12]), false},
	} {
		jest, err := maMiejsceZdjecia(bytes.NewReader(p.plik), p.format)
		if err != nil || jest != p.chce {
			t.Errorf("%s: znaleziono=%t i błąd %v, a miało być %t", nazwa, jest, err, p.chce)
		}
	}
}
