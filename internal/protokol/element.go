// Część wspólna wszystkich rodzajów elementów. Nowy rodzaj to osobny plik i jedna linia w czytajElement.

package protokol

import (
	"encoding/json"
	"errors"
	"uuid"
)

// Element to jedna rzecz na tablicy. Wyglad zawiera tylko sprawdzone pola, właściwe dla rodzaju.
type Element struct {
	ID     uuid.UUID
	Rodzaj string
	Obrys  Obrys
	Wyglad json.RawMessage
	Obraz  string // skrót pliku, który element pokazuje, pusty, gdy żadnego
}

// Obrys to najmniejszy prostokąt, w którym mieści się cały element, w dziesiątych częściach jednostki.
type Obrys struct{ X0, Y0, X1, Y1 int64 }

func (o Obrys) powiekszony(odleglosc int64) Obrys {
	return Obrys{X0: o.X0 - odleglosc, Y0: o.Y0 - odleglosc, X1: o.X1 + odleglosc, Y1: o.Y1 + odleglosc}
}

func czytajElement(dane []byte) (Element, error) {
	var wspolne struct {
		ID     string `json:"id"`
		Rodzaj string `json:"rodzaj"`
	}
	if err := dekoduj(dane, &wspolne); err != nil {
		return Element{}, err
	}
	id, err := czytajID(wspolne.ID)
	if err != nil {
		return Element{}, err
	}
	element := Element{ID: id, Rodzaj: wspolne.Rodzaj}
	switch wspolne.Rodzaj {
	case "kreska":
		element.Obrys, element.Wyglad, err = czytajKreske(dane)
	case "ksztalt":
		element.Obrys, element.Wyglad, err = czytajKsztalt(dane)
	case "strzalka":
		element.Obrys, element.Wyglad, err = czytajStrzalke(dane)
	case "tekst":
		element.Obrys, element.Wyglad, err = czytajTekst(dane)
	case "obraz":
		element.Obrys, element.Wyglad, element.Obraz, err = czytajObraz(dane)
	default:
		err = errors.New("nieznany rodzaj elementu")
	}
	return element, err
}
