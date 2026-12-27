// Obraz: skrót pliku wysłanego wcześniej przez HTTP i prostokąt, w którym go widać.

package protokol

import (
	"encoding/json"
	"errors"
	"regexp"
)

const maksBokObrazu = 1_000_000 // w dziesiątych częściach jednostki

var wzorSkrotu = regexp.MustCompile(`^[0-9a-f]{64}$`)

// X i Y to lewy górny róg.
type obraz struct {
	Skrot     string `json:"skrot"`
	X         *int64 `json:"x"`
	Y         *int64 `json:"y"`
	Szerokosc int64  `json:"szerokosc"`
	Wysokosc  int64  `json:"wysokosc"`
}

// czytajObraz, tak jak czytajKreske, składa wygląd na nowo. Czy plik jest na tablicy, wie dopiero baza.
func czytajObraz(dane []byte) (obrys Obrys, wyglad json.RawMessage, skrot string, err error) {
	var o obraz
	if err := dekoduj(dane, &o); err != nil {
		return Obrys{}, nil, "", err
	}
	if !wzorSkrotu.MatchString(o.Skrot) {
		return Obrys{}, nil, "", errors.New("skrót obrazu musi mieć 64 cyfry szesnastkowe, małymi literami")
	}
	rog, err := czytajPunkt(o.X, o.Y)
	if err != nil {
		return Obrys{}, nil, "", err
	}
	if err := wZakresie("szerokość", o.Szerokosc, 1, maksBokObrazu); err != nil {
		return Obrys{}, nil, "", err
	}
	if err := wZakresie("wysokość", o.Wysokosc, 1, maksBokObrazu); err != nil {
		return Obrys{}, nil, "", err
	}
	wyglad, err = json.Marshal(o)
	return Obrys{X0: rog.X, Y0: rog.Y, X1: rog.X + o.Szerokosc, Y1: rog.Y + o.Wysokosc}, wyglad, o.Skrot, err
}
