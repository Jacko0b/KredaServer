// Strzałka: prosta linia, która może mieć grot na każdym z końców. Bez grotów to zwykła linia.

package protokol

import (
	"encoding/json"
	"errors"
)

const (
	// maksDrogaStrzalki pozwala poprowadzić strzałkę przez całą tablicę.
	maksDrogaStrzalki = 2 * MaksWspolrzedna

	bezGrotow = "brak"
)

// X i Y to początek, a Dx i Dy droga do końca. Wskaźniki odróżniają brak liczby od zera.
type strzalka struct {
	X     *int64 `json:"x"`
	Y     *int64 `json:"y"`
	Dx    *int64 `json:"dx"`
	Dy    *int64 `json:"dy"`
	Groty string `json:"groty"`
	styl
}

// czytajStrzalke, tak jak czytajKreske, składa wygląd na nowo. Przypięć w nim nie ma, bo baza trzyma je osobno.
func czytajStrzalke(dane []byte) (Obrys, json.RawMessage, Przypiecia, error) {
	var s strzalka
	if err := dekoduj(dane, &s); err != nil {
		return Obrys{}, nil, nil, err
	}
	switch s.Groty {
	case bezGrotow, "poczatek", "koniec", "oba":
	default:
		return Obrys{}, nil, nil, errors.New("groty muszą mieć wartość brak, poczatek, koniec albo oba")
	}
	if err := s.sprawdz(); err != nil {
		return Obrys{}, nil, nil, err
	}
	obrys, err := s.obrys()
	if err != nil {
		return Obrys{}, nil, nil, err
	}
	przypiecia, err := czytajPrzypiecia(dane)
	if err != nil {
		return Obrys{}, nil, nil, err
	}
	wyglad, err := json.Marshal(s)
	return obrys, wyglad, przypiecia, err
}

func (s strzalka) obrys() (Obrys, error) {
	od, err := czytajPunkt(s.X, s.Y)
	if err != nil {
		return Obrys{}, err
	}
	if s.Dx == nil || s.Dy == nil {
		return Obrys{}, errors.New("brakuje dx albo dy")
	}
	if err := wZakresie("dx", *s.Dx, -maksDrogaStrzalki, maksDrogaStrzalki); err != nil {
		return Obrys{}, err
	}
	if err := wZakresie("dy", *s.Dy, -maksDrogaStrzalki, maksDrogaStrzalki); err != nil {
		return Obrys{}, err
	}
	do := Punkt{X: od.X + *s.Dx, Y: od.Y + *s.Dy}
	o := Obrys{X0: min(od.X, do.X), Y0: min(od.Y, do.Y), X1: max(od.X, do.X), Y1: max(od.Y, do.Y)}
	if s.Groty == bezGrotow {
		return s.zGruboscia(o), sprawdzPunkt(do.X, do.Y)
	}
	return o.powiekszony((s.bokGrotu() + 1) / 2), sprawdzPunkt(do.X, do.Y)
}

// bokGrotu to długość i zarazem szerokość grotu. Przy krótkiej strzałce przeglądarka rysuje mniejszy.
func (s strzalka) bokGrotu() int64 {
	return 3*s.Grubosc + 60
}
