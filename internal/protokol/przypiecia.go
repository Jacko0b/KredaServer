// Przypięcia strzałki: które jej końce leżą na obrysie innego elementu i w którym jego miejscu.

package protokol

import (
	"errors"
	"fmt"
	"uuid"
)

// Przypiecie to miejsce na obrysie elementu: część jego szerokości i wysokości, od 0 do 1.
type Przypiecie struct {
	Element uuid.UUID `json:"element"`
	X       float64   `json:"x"`
	Y       float64   `json:"y"`
}

// Przypiecia mają klucz "poczatek" albo "koniec". Wolnego końca w nich nie ma.
type Przypiecia map[string]Przypiecie

// Wskaźniki odróżniają brak końca lub liczby od zera.
type surowePrzypiecie struct {
	Element string   `json:"element"`
	X       *float64 `json:"x"`
	Y       *float64 `json:"y"`
}

// czytajPrzypiecia nie sprawdza, czy elementy są na tablicy, bo to wie dopiero baza.
func czytajPrzypiecia(dane []byte) (Przypiecia, error) {
	var s struct {
		Przypiecia struct {
			Poczatek *surowePrzypiecie `json:"poczatek"`
			Koniec   *surowePrzypiecie `json:"koniec"`
		} `json:"przypiecia"`
	}
	if err := dekoduj(dane, &s); err != nil {
		return nil, err
	}
	przypiecia := Przypiecia{}
	for nazwa, surowe := range map[string]*surowePrzypiecie{"poczatek": s.Przypiecia.Poczatek, "koniec": s.Przypiecia.Koniec} {
		if surowe == nil {
			continue
		}
		p, err := surowe.sprawdzone()
		if err != nil {
			return nil, fmt.Errorf("przypięcie: %w", err)
		}
		przypiecia[nazwa] = p
	}
	return przypiecia, nil
}

func (s surowePrzypiecie) sprawdzone() (Przypiecie, error) {
	id, err := czytajID(s.Element)
	if err != nil {
		return Przypiecie{}, err
	}
	if s.X == nil || s.Y == nil {
		return Przypiecie{}, errors.New("brakuje x albo y")
	}
	if min(*s.X, *s.Y) < 0 || max(*s.X, *s.Y) > 1 {
		return Przypiecie{}, errors.New("x i y muszą mieścić się od 0 do 1")
	}
	return Przypiecie{Element: id, X: *s.X, Y: *s.Y}, nil
}
