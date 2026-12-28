// Kształt: prostokąt albo koło z obrysem, wypełnieniem albo oboma, wpisany w podany prostokąt.

package protokol

import (
	"encoding/json"
	"errors"
)

// maksBokKsztaltu pozwala rozciągnąć kształt przez całą tablicę.
const maksBokKsztaltu = 2 * MaksWspolrzedna

// gruboscBrzegu ma linia w kolorze wypełnienia, która domyka kształt bez obrysu, więc płaski też widać.
const gruboscBrzegu = 10

// X i Y to lewy górny róg środka linii. Wskaźniki odróżniają brak boku od zera, które ma płaski kształt.
type ksztalt struct {
	Figura    string `json:"figura"`
	X         *int64 `json:"x"`
	Y         *int64 `json:"y"`
	Szerokosc *int64 `json:"szerokosc"`
	Wysokosc  *int64 `json:"wysokosc"`
	styl
	Wypelnienie string `json:"wypelnienie,omitempty"`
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
	if err := k.sprawdzWyglad(); err != nil {
		return Obrys{}, nil, err
	}
	obrys, err := k.obrys()
	if err != nil {
		return Obrys{}, nil, err
	}
	wyglad, err := json.Marshal(k)
	return obrys, wyglad, err
}

// sprawdzWyglad traktuje pusty kolor jak brak tej części.
func (k ksztalt) sprawdzWyglad() error {
	if k.Kolor == "" && k.Wypelnienie == "" {
		return errors.New("kształt musi mieć obrys albo wypełnienie")
	}
	if k.Kolor != "" {
		if err := sprawdzKolor("kolor", k.Kolor); err != nil {
			return err
		}
	}
	if k.Wypelnienie != "" {
		if err := sprawdzKolor("wypełnienie", k.Wypelnienie); err != nil {
			return err
		}
	}
	return k.sprawdzLinie()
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
	linia := k.styl
	if k.Kolor == "" {
		linia.Grubosc = gruboscBrzegu
	}
	return linia.zGruboscia(o), sprawdzPunkt(o.X1, o.Y1)
}
