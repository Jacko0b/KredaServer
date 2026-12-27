// Kreska i ślad lasera: punkt początkowy i lista przesunięć, przy każdym opcjonalny nacisk pena.

package protokol

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
)

// Współrzędne i grubość są w dziesiątych częściach jednostki.
const (
	// MaksWspolrzedna to granica tablicy, w każdą stronę od jej środka.
	MaksWspolrzedna = 1_000_000_000

	maksPrzesuniec = 5000
	maksNacisk     = 1000
	maksGrubosc    = 1000
	maksKrycie     = 100
)

var wzorKoloru = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Wskaźniki odróżniają brak liczby od zera, które jest poprawną współrzędną.
type linia struct {
	X            *int64     `json:"x"`
	Y            *int64     `json:"y"`
	Przesuniecia [][]*int64 `json:"przesuniecia"` // każde to [dx, dy] albo [dx, dy, nacisk]
}

type kreska struct {
	linia
	Kolor   string `json:"kolor"`
	Grubosc int64  `json:"grubosc"`
	Krycie  int64  `json:"krycie"`
}

// czytajKreske zwraca wygląd złożony na nowo z odczytanych pól, więc nieznane pola nie trafiają do bazy.
func czytajKreske(dane []byte) (Obrys, json.RawMessage, error) {
	var k kreska
	if err := dekoduj(dane, &k); err != nil {
		return Obrys{}, nil, err
	}
	if err := k.sprawdzStyl(); err != nil {
		return Obrys{}, nil, err
	}
	obrys, err := k.obrys()
	if err != nil {
		return Obrys{}, nil, err
	}
	wyglad, err := json.Marshal(k)
	return obrys, wyglad, err
}

// czytajLaser, tak jak czytajKreske, składa treść na nowo, więc nieznane pola, np. kolor, nie trafiają do innych.
func czytajLaser(dane []byte) (Laser, error) {
	var l linia
	if err := dekoduj(dane, &l); err != nil {
		return Laser{}, err
	}
	obrys, err := l.obrys()
	if err != nil {
		return Laser{}, err
	}
	tresc, err := json.Marshal(l)
	return Laser{Obrys: obrys, Tresc: tresc}, err
}

func (k kreska) sprawdzStyl() error {
	if !wzorKoloru.MatchString(k.Kolor) {
		return errors.New("kolor musi mieć postać #rrggbb")
	}
	if err := wZakresie("grubość", k.Grubosc, 1, maksGrubosc); err != nil {
		return err
	}
	return wZakresie("krycie", k.Krycie, 1, maksKrycie)
}

// obrys kreski jest szerszy od obrysu punktów, bo linia wystaje poza nie o połowę grubości.
func (k kreska) obrys() (Obrys, error) {
	o, err := k.linia.obrys()
	if err != nil {
		return Obrys{}, err
	}
	polowa := (k.Grubosc + 1) / 2
	return Obrys{X0: o.X0 - polowa, Y0: o.Y0 - polowa, X1: o.X1 + polowa, Y1: o.Y1 + polowa}, nil
}

// obrys przechodzi po wszystkich punktach i przy okazji je sprawdza.
func (l linia) obrys() (Obrys, error) {
	poczatek, err := czytajPunkt(l.X, l.Y)
	if err != nil {
		return Obrys{}, err
	}
	if l.Przesuniecia == nil {
		return Obrys{}, errors.New("brakuje listy przesunięć")
	}
	if len(l.Przesuniecia) > maksPrzesuniec {
		return Obrys{}, fmt.Errorf("linia ma %d przesunięć, a może mieć najwyżej %d", len(l.Przesuniecia), maksPrzesuniec)
	}
	x, y := poczatek.X, poczatek.Y
	o := Obrys{X0: x, Y0: y, X1: x, Y1: y}
	for i, p := range l.Przesuniecia {
		if (len(p) != 2 && len(p) != 3) || slices.Contains(p, nil) {
			return Obrys{}, fmt.Errorf("przesunięcie %d musi mieć postać [dx, dy] albo [dx, dy, nacisk]", i+1)
		}
		if len(p) == 3 {
			if err := wZakresie("nacisk", *p[2], 0, maksNacisk); err != nil {
				return Obrys{}, fmt.Errorf("przesunięcie %d: %w", i+1, err)
			}
		}
		x, y = x+*p[0], y+*p[1]
		if err := sprawdzPunkt(x, y); err != nil {
			return Obrys{}, fmt.Errorf("przesunięcie %d: %w", i+1, err)
		}
		o = Obrys{X0: min(o.X0, x), Y0: min(o.Y0, y), X1: max(o.X1, x), Y1: max(o.Y1, y)}
	}
	return o, nil
}

// czytajPunkt odróżnia brak współrzędnej od zera.
func czytajPunkt(x, y *int64) (Punkt, error) {
	if x == nil || y == nil {
		return Punkt{}, errors.New("brakuje x albo y")
	}
	return Punkt{X: *x, Y: *y}, sprawdzPunkt(*x, *y)
}

func sprawdzPunkt(x, y int64) error {
	if err := wZakresie("x", x, -MaksWspolrzedna, MaksWspolrzedna); err != nil {
		return err
	}
	return wZakresie("y", y, -MaksWspolrzedna, MaksWspolrzedna)
}

func wZakresie(nazwa string, wartosc, od, do int64) error {
	if wartosc < od || wartosc > do {
		return fmt.Errorf("%s musi być od %d do %d", nazwa, od, do)
	}
	return nil
}
