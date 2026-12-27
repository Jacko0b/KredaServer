// Kształt: prostokąt albo koło, czyli sam obrys o stałej grubości, wpisany w podany prostokąt.

package protokol

import (
	"encoding/json"
	"errors"
)

// maksBokKsztaltu pozwala rozciągnąć kształt przez całą tablicę.
const maksBokKsztaltu = 2 * MaksWspolrzedna

// X i Y to lewy górny róg środka linii. Wskaźniki odróżniają brak boku od zera, które ma płaski kształt.
type ksztalt struct {
	Figura    string `json:"figura"`
	X         *int64 `json:"x"`
	Y         *int64 `json:"y"`
	Szerokosc *int64 `json:"szerokosc"`
	Wysokosc  *int64 `json:"wysokosc"`
	styl
}

// czytajKsztalt, tak jak czytajKreske, składa wygląd na nowo.
func czytajKsztalt(dane []byte) (Obrys, json.RawMessage, error) {
	var k ksztalt
	if err := dekoduj(dane, &k); err != nil {
		return Obrys{}, nil, err
	}
	if k.Figura != "prostokat" && k.Figura != "kolo" {
		return Obrys{}, nil, errors.New("figura musi być prostokątem (prostokat) albo kołem (kolo)")
	}
	if err := k.sprawdz(); err != nil {
		return Obrys{}, nil, err
	}
	obrys, err := k.obrys()
	if err != nil {
		return Obrys{}, nil, err
	}
	wyglad, err := json.Marshal(k)
	return obrys, wyglad, err
}

func (k ksztalt) obrys() (Obrys, error) {
	rog, err := czytajPunkt(k.X, k.Y)
	if err != nil {
		return Obrys{}, err
	}
	if k.Szerokosc == nil || k.Wysokosc == nil {
		return Obrys{}, errors.New("brakuje szerokości albo wysokości")
	}
	if err := wZakresie("szerokość", *k.Szerokosc, 0, maksBokKsztaltu); err != nil {
		return Obrys{}, err
	}
	if err := wZakresie("wysokość", *k.Wysokosc, 0, maksBokKsztaltu); err != nil {
		return Obrys{}, err
	}
	o := Obrys{X0: rog.X, Y0: rog.Y, X1: rog.X + *k.Szerokosc, Y1: rog.Y + *k.Wysokosc}
	return k.zGruboscia(o), sprawdzPunkt(o.X1, o.Y1)
}
