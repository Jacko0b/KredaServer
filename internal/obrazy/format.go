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
	if _, err := plik.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	wymiary, format, err := image.DecodeConfig(plik)
	if err != nil || wymiary.Width < 1 || wymiary.Height < 1 {
		return "", ErrNieObraz
	}
	if int64(wymiary.Width)*int64(wymiary.Height) > maksPikseli {
		return "", ErrZaDuzoPikseli
	}
	zMiejscem, err := maMiejsceZdjecia(plik, format)
	if err != nil {
		return "", fmt.Errorf("szukanie miejsca zdjęcia: %w", err)
	}
	if zMiejscem {
		return "", ErrZMiejscem
	}
	return "image/" + format, nil
}
