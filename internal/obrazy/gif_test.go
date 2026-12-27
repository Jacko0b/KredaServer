// Testy rozmiaru GIF: klatki większe od ekranu, bloki, które trzeba po drodze pominąć, i pliki uszkodzone.

package obrazy

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func naglowekGIF(szerokosc, wysokosc uint16) []byte {
	b := binary.LittleEndian.AppendUint16([]byte("GIF89a"), szerokosc)
	return append(binary.LittleEndian.AppendUint16(b, wysokosc), 0, 0, 0)
}

func klatkaGIF(lewo, gora, szerokosc, wysokosc uint16) []byte {
	b := []byte{0x2C}
	for _, liczba := range []uint16{lewo, gora, szerokosc, wysokosc} {
		b = binary.LittleEndian.AppendUint16(b, liczba)
	}
	return append(b, 0, 2, 2, 0x44, 0x01, 0) // flagi, ustawienie kompresji, część o dwóch bajtach i część pusta
}

func TestLimitPikseliGIF(t *testing.T) {
	sklej := func(czesci ...[]byte) []byte { return bytes.Join(czesci, nil) }
	maly, mala, duza := naglowekGIF(1, 1), klatkaGIF(0, 0, 1, 1), klatkaGIF(0, 0, 20_000, 20_000)
	koniec := []byte{0x3B}
	komentarz := []byte{0x21, 0xFE, 3, 0x2C, 0x3B, 0x2C, 1, 0x3B, 0} // w treści ma bajty, od których zaczynają się bloki

	for nazwa, p := range map[string]struct {
		plik []byte
		chce error
	}{
		"mała klatka":                      {sklej(maly, mala, koniec), nil},
		"duży ekran":                       {sklej(naglowekGIF(20_000, 20_000), mala, koniec), ErrZaDuzoPikseli},
		"duża klatka na małym ekranie":     {sklej(maly, duza, koniec), ErrZaDuzoPikseli},
		"duża druga klatka":                {sklej(maly, mala, duza, koniec), ErrZaDuzoPikseli},
		"duża klatka za komentarzem":       {sklej(maly, komentarz, duza, koniec), ErrZaDuzoPikseli},
		"mała klatka daleko od ekranu":     {sklej(maly, klatkaGIF(20_000, 20_000, 1, 1), koniec), ErrZaDuzoPikseli},
		"klatka trochę większa od ekranu":  {sklej(maly, klatkaGIF(5, 5, 100, 100), koniec), nil},
		"duża klatka w urwanym pliku":      {sklej(maly, duza[:12]), ErrZaDuzoPikseli},
		"dane za końcem obrazu":            {sklej(maly, mala, koniec, duza), nil},
		"nieznany blok":                    {sklej(maly, mala, []byte{0x07}, duza, koniec), ErrNieObraz},
		"sterowanie o niezwykłej długości": {sklej(maly, []byte{0x21, 0xF9, 1, 0, 0}, mala, koniec), ErrNieObraz},
	} {
		if _, err := sprawdzObraz(bytes.NewReader(p.plik)); !errors.Is(err, p.chce) {
			t.Errorf("%s: błąd %v, a miał być %v", nazwa, err, p.chce)
		}
	}
}

// Klatki mają własne tablice kolorów, opóźnienia i położenie, a treść zajmuje wiele części.
func TestZwyklyAnimowanyGIF(t *testing.T) {
	kolory := color.Palette{color.Black, color.White, color.Gray{Y: 128}}
	animacja := gif.GIF{Config: image.Config{ColorModel: kolory, Width: 300, Height: 200}}
	for i := range 3 {
		klatka := image.NewPaletted(image.Rect(10*i, 5*i, 300, 200), kolory[i%2:])
		for j := range klatka.Pix {
			klatka.Pix[j] = uint8(j * j % 2) //nolint:gosec // 0 albo 1
		}
		animacja.Image = append(animacja.Image, klatka)
		animacja.Delay = append(animacja.Delay, 10)
	}
	var plik bytes.Buffer
	sprawdz(t, gif.EncodeAll(&plik, &animacja))

	if typ, err := sprawdzObraz(bytes.NewReader(plik.Bytes())); err != nil || typ != "image/gif" {
		t.Errorf("typ %q i błąd %v, a miał być image/gif", typ, err)
	}
	if zasieg, err := zasiegGIF(&plik); err != nil || zasieg != image.Pt(300, 200) {
		t.Errorf("rozmiar %v i błąd %v, a miało być 300×200", zasieg, err)
	}
}
