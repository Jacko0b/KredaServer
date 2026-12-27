// Sprawdzanie, czy plik jest obrazem, który Kreda przyjmuje. Czyta nagłówki i nie rozpakowuje samego obrazu.

package obrazy

import (
	"fmt"
	"image"
	_ "image/gif" // każdy z tych pakietów uczy image.DecodeConfig jednego formatu
	_ "image/jpeg"
	_ "image/png"
	"io"

	_ "golang.org/x/image/webp" // to samo dla WebP, którego nie ma w bibliotece standardowej
)

const maksPikseli = 50_000_000

// sprawdzObraz zwraca typ obrazu, np. "image/png", albo powód odmowy.
func sprawdzObraz(plik io.ReadSeeker) (string, error) {
	rozmiar, format, err := rozmiarObrazu(plik)
	if err != nil {
		return "", err
	}
	if rozmiar.X < 1 || rozmiar.Y < 1 {
		return "", ErrNieObraz
	}
	if int64(rozmiar.X)*int64(rozmiar.Y) > maksPikseli {
		return "", ErrZaDuzoPikseli
	}
	zGPS, err := maGPS(plik, format)
	if err != nil {
		return "", fmt.Errorf("szukanie danych GPS: %w", err)
	}
	if zGPS {
		return "", ErrZGPS
	}
	return "image/" + format, nil
}

// rozmiarObrazu zwraca rozmiar w pikselach i nazwę formatu.
func rozmiarObrazu(plik io.ReadSeeker) (image.Point, string, error) {
	if _, err := plik.Seek(0, io.SeekStart); err != nil {
		return image.Point{}, "", err
	}
	wymiary, format, err := image.DecodeConfig(plik)
	if err != nil {
		return image.Point{}, "", ErrNieObraz
	}
	if format != "gif" {
		return image.Pt(wymiary.Width, wymiary.Height), format, nil
	}
	// DecodeConfig podaje dla GIF tylko rozmiar ekranu, a klatki mogą być większe.
	if _, err := plik.Seek(0, io.SeekStart); err != nil {
		return image.Point{}, "", err
	}
	zasieg, err := zasiegGIF(plik)
	return zasieg, format, err
}
