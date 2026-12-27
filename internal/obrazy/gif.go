// Rozmiar obrazu GIF odczytany z nagłówka i położenia klatek, bez rozpakowywania pikseli.

package obrazy

import (
	"bufio"
	"encoding/binary"
	"image"
	"io"
)

// zasiegGIF zwraca rozmiar, który mieści ekran i wszystkie klatki. Klatka może wychodzić poza ekran zapisany w nagłówku,
// a przeglądarka powiększa wtedy do niej cały obraz.
func zasiegGIF(plik io.Reader) (image.Point, error) {
	r := bufio.NewReaderSize(plik, buforCzytania)
	naglowek := make([]byte, 13) // podpis, szerokość i wysokość ekranu, flagi i dwa bajty bez znaczenia dla rozmiaru
	if _, err := io.ReadFull(r, naglowek); err != nil {
		return image.Point{}, err
	}
	zasieg := punktGIF(naglowek[6:])
	err := pominKolory(r, naglowek[10])
	if err == nil {
		err = poszerzDoKlatek(r, &zasieg)
	}
	if koniecPliku(err) { // także urwanego: klatek, których w nim nie ma, nikt nie narysuje
		err = nil
	}
	return zasieg, err
}

func poszerzDoKlatek(r *bufio.Reader, zasieg *image.Point) error {
	const rozszerzenie, klatka, koniec = 0x21, 0x2C, 0x3B
	for {
		rodzaj, err := r.ReadByte()
		if err != nil {
			return err
		}
		switch rodzaj {
		case rozszerzenie:
			err = pominRozszerzenie(r)
		case klatka:
			err = poszerzDoKlatki(r, zasieg)
		case koniec:
			return nil
		default: // nie wiadomo, gdzie zaczyna się następny blok, więc nie da się znaleźć dalszych klatek
			return ErrNieObraz
		}
		if err != nil {
			return err
		}
	}
}

func poszerzDoKlatki(r *bufio.Reader, zasieg *image.Point) error {
	opis := make([]byte, 9) // lewy górny róg, rozmiar i flagi
	if _, err := io.ReadFull(r, opis); err != nil {
		return err
	}
	rog := punktGIF(opis).Add(punktGIF(opis[4:]))
	zasieg.X, zasieg.Y = max(zasieg.X, rog.X), max(zasieg.Y, rog.Y)
	if err := pominKolory(r, opis[8]); err != nil {
		return err
	}
	if _, err := r.Discard(1); err != nil { // ustawienie kompresji
		return err
	}
	return pominCzesci(r)
}

func pominRozszerzenie(r *bufio.Reader) error {
	const sterowanie, dlugoscSterowania = 0xF9, 4
	naglowek, err := r.Peek(2) // rodzaj i długość pierwszej części
	if err != nil {
		return err
	}
	// Przy innej długości programy różnie rozumieją, gdzie ten blok się kończy, więc widziałyby inne klatki.
	if naglowek[0] == sterowanie && naglowek[1] != dlugoscSterowania {
		return ErrNieObraz
	}
	if _, err := r.Discard(1); err != nil {
		return err
	}
	return pominCzesci(r)
}

// pominCzesci przechodzi przez treść bloku: części poprzedzone długością, aż do części pustej.
func pominCzesci(r *bufio.Reader) error {
	for {
		dlugosc, err := r.ReadByte()
		if err != nil || dlugosc == 0 {
			return err
		}
		if _, err := r.Discard(int(dlugosc)); err != nil {
			return err
		}
	}
}

// pominKolory pomija tablicę kolorów, jeśli według flag jest w tym miejscu.
func pominKolory(r *bufio.Reader, flagi byte) error {
	if flagi&0x80 == 0 {
		return nil
	}
	_, err := r.Discard(3 << (1 + flagi&7))
	return err
}

func punktGIF(b []byte) image.Point {
	return image.Pt(int(binary.LittleEndian.Uint16(b)), int(binary.LittleEndian.Uint16(b[2:])))
}
