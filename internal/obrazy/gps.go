// Szukanie danych o miejscu zrobienia zdjęcia: wskazania na dane GPS w blokach EXIF i współrzędnych w opisie XMP.
// Plik czyta strumieniem, bo cały nie może trafić do pamięci.

package obrazy

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

const (
	buforCzytania = 32 << 10
	znacznikGPS   = 0x8825 // pole EXIF, które wskazuje katalog z danymi GPS
	dlugoscWpisu  = 12     // bajtów jednego pola EXIF
)

// współrzędne w XMP mają nazwy exif:GPSLatitude i exif:GPSLongitude, zawsze obie.
var wspolrzedneXMP = []byte("GPSLatitude")

// blok to część pliku, której nagłówek został już przeczytany.
type blok struct {
	exif  bool
	bajty int64 // długość treści
	potem int   // bajty między treścią a następnym blokiem
}

// budowa mówi, jak przejść po blokach pliku. GIF jej nie ma, bo nie przechowuje EXIF.
type budowa struct {
	poczatek int // bajtów przed pierwszym blokiem
	nastepny func(*bufio.Reader) (blok, error)
}

var budowy = map[string]budowa{
	"jpeg": {0, nastepnyJPEG},
	"png":  {8, nastepnyPNG},
	"webp": {12, nastepnyWebP},
}

func maGPS(plik io.ReadSeeker, format string) (bool, error) {
	if _, err := plik.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	// XMP to zwykły tekst w jednym kawałku, w każdym formacie taki sam.
	if jest, err := zawiera(plik, wspolrzedneXMP); jest || err != nil {
		return jest, err
	}
	b, maBloki := budowy[format]
	if !maBloki {
		return false, nil
	}
	if _, err := plik.Seek(int64(b.poczatek), io.SeekStart); err != nil {
		return false, err
	}
	jest, err := exifWskazujeGPS(bufio.NewReaderSize(plik, buforCzytania), b.nastepny)
	if koniecPliku(err) {
		return false, nil
	}
	return jest, err
}

// koniecPliku rozpoznaje też plik urwany w środku bloku.
func koniecPliku(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func zawiera(plik io.Reader, szukane []byte) (bool, error) {
	r := bufio.NewReaderSize(plik, buforCzytania)
	for {
		okno, err := r.Peek(buforCzytania)
		if bytes.Contains(okno, szukane) {
			return true, nil
		}
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		// Szukane może zaczynać się w tym oknie, a kończyć w następnym.
		if _, err := r.Discard(len(okno) - len(szukane) + 1); err != nil {
			return false, err
		}
	}
}

// exifWskazujeGPS kończy się błędem io.EOF, gdy w żadnym bloku nie znajdzie danych GPS.
func exifWskazujeGPS(r *bufio.Reader, nastepny func(*bufio.Reader) (blok, error)) (bool, error) {
	for {
		b, err := nastepny(r)
		if err != nil {
			return false, err
		}
		tresc := &io.LimitedReader{R: r, N: b.bajty}
		if b.exif {
			jest, err := wskazujeGPS(tresc)
			if jest {
				return true, nil
			}
			// Blok krótszy, niż sam zapowiada, jest uszkodzony, ale za nim mogą być następne.
			if err != nil && !koniecPliku(err) {
				return false, err
			}
		}
		if _, err := r.Discard(int(tresc.N) + b.potem); err != nil {
			return false, err
		}
	}
}

// nastepnyJPEG szuka znacznika 0xFF. Przechodzi też przez dane obrazu, bo telefony dopisują za nim drugi obraz z własnym EXIF.
func nastepnyJPEG(r *bufio.Reader) (blok, error) {
	for {
		if _, err := r.ReadSlice(0xFF); errors.Is(err, bufio.ErrBufferFull) {
			continue
		} else if err != nil {
			return blok{}, err
		}
		znacznik, err := r.ReadByte()
		if err != nil {
			return blok{}, err
		}
		if znacznik == 0xFF { // wypełnienie przed właściwym znacznikiem
			if err := r.UnreadByte(); err != nil {
				return blok{}, err
			}
			continue
		}
		if znacznik < 0xC0 || (znacznik >= 0xD0 && znacznik <= 0xD9) {
			continue // te nie mają treści
		}
		dlugosc := make([]byte, 2)
		if _, err := io.ReadFull(r, dlugosc); err != nil {
			return blok{}, err
		}
		const app1 = 0xE1
		// Długość obejmuje też dwa bajty, w których jest zapisana.
		return blok{exif: znacznik == app1, bajty: max(int64(binary.BigEndian.Uint16(dlugosc))-2, 0)}, nil
	}
}

func nastepnyPNG(r *bufio.Reader) (blok, error) {
	naglowek := make([]byte, 8) // długość i typ
	if _, err := io.ReadFull(r, naglowek); err != nil {
		return blok{}, err
	}
	const sumaKontrolna = 4
	bajty := int64(binary.BigEndian.Uint32(naglowek))
	return blok{exif: string(naglowek[4:]) == "eXIf", bajty: bajty, potem: sumaKontrolna}, nil
}

func nastepnyWebP(r *bufio.Reader) (blok, error) {
	naglowek := make([]byte, 8) // typ i długość
	if _, err := io.ReadFull(r, naglowek); err != nil {
		return blok{}, err
	}
	bajty := int64(binary.LittleEndian.Uint32(naglowek[4:]))
	doParzystej := int(bajty % 2)
	return blok{exif: string(naglowek[:4]) == "EXIF", bajty: bajty, potem: doParzystej}, nil
}

// wskazujeGPS czyta główny katalog EXIF. Sam katalog GPS jest gdzie indziej, ale wystarczy, że plik na niego wskazuje.
func wskazujeGPS(r io.Reader) (bool, error) {
	naglowek := make([]byte, 8)
	if _, err := io.ReadFull(r, naglowek); err != nil {
		return false, err
	}
	// JPEG ma ten przedrostek zawsze, WebP czasami, a PNG nigdy. Właściwy nagłówek zaczyna się dopiero za nim.
	if reszta, jest := bytes.CutPrefix(naglowek, []byte("Exif\x00\x00")); jest {
		ile := copy(naglowek, reszta)
		if _, err := io.ReadFull(r, naglowek[ile:]); err != nil {
			return false, err
		}
	}
	var liczby binary.ByteOrder
	switch string(naglowek[:4]) {
	case "II*\x00":
		liczby = binary.LittleEndian
	case "MM\x00*":
		liczby = binary.BigEndian
	default:
		return false, nil // np. XMP, który w JPEG też jest w APP1
	}
	doKatalogu := int64(liczby.Uint32(naglowek[4:])) - int64(len(naglowek))
	if _, err := io.CopyN(io.Discard, r, doKatalogu); err != nil {
		return false, err
	}
	ilePol := make([]byte, 2)
	if _, err := io.ReadFull(r, ilePol); err != nil {
		return false, err
	}
	pole := make([]byte, dlugoscWpisu)
	for range liczby.Uint16(ilePol) {
		if _, err := io.ReadFull(r, pole); err != nil {
			return false, err
		}
		if liczby.Uint16(pole) == znacznikGPS {
			return true, nil
		}
	}
	return false, nil
}
