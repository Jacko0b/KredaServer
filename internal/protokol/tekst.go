// Tekst: fragmenty z własnym rozmiarem i kolorem w prostokącie, który zmierzyła przeglądarka, bo serwer nie zna czcionki.

package protokol

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maksBokTekstu    = 2 * MaksWspolrzedna
	maksFragmentow   = 500
	maksZnakow       = 10_000
	maksRozmiarLiter = 100_000 // w dziesiątych częściach jednostki
	czescWystajaca   = 10      // litery wystają poza swój prostokąt najwyżej o dziesiątą część rozmiaru
)

type fragment struct {
	Tekst   string `json:"tekst"`
	Rozmiar int64  `json:"rozmiar"`
	Kolor   string `json:"kolor"`
}

// X i Y to lewy górny róg.
type tekst struct {
	X         *int64     `json:"x"`
	Y         *int64     `json:"y"`
	Szerokosc int64      `json:"szerokosc"`
	Wysokosc  int64      `json:"wysokosc"`
	Fragmenty []fragment `json:"fragmenty"`
}

// czytajTekst, tak jak czytajKreske, składa wygląd na nowo.
func czytajTekst(dane []byte) (Obrys, json.RawMessage, error) {
	var t tekst
	if err := dekoduj(dane, &t); err != nil {
		return Obrys{}, nil, err
	}
	if err := t.sprawdzFragmenty(); err != nil {
		return Obrys{}, nil, err
	}
	obrys, err := t.obrys()
	if err != nil {
		return Obrys{}, nil, err
	}
	wyglad, err := json.Marshal(t)
	return obrys, wyglad, err
}

func (t tekst) sprawdzFragmenty() error {
	if len(t.Fragmenty) == 0 || len(t.Fragmenty) > maksFragmentow {
		return fmt.Errorf("tekst musi mieć od 1 do %d fragmentów", maksFragmentow)
	}
	znaki, widoczny := 0, false
	for i, f := range t.Fragmenty {
		if err := f.sprawdz(); err != nil {
			return fmt.Errorf("fragment %d: %w", i+1, err)
		}
		znaki += utf8.RuneCountInString(f.Tekst)
		widoczny = widoczny || strings.TrimSpace(f.Tekst) != ""
	}
	if znaki > maksZnakow {
		return fmt.Errorf("tekst ma %d znaków, a może mieć najwyżej %d", znaki, maksZnakow)
	}
	if !widoczny {
		return errors.New("tekst nie może mieć samych spacji i pustych wierszy")
	}
	return nil
}

func (f fragment) sprawdz() error {
	if f.Tekst == "" {
		return errors.New("nie może być pusty")
	}
	if strings.ContainsFunc(f.Tekst, func(znak rune) bool { return znak != '\n' && unicode.IsControl(znak) }) {
		return errors.New("ma niedozwolony znak sterujący")
	}
	if err := wZakresie("rozmiar", f.Rozmiar, 1, maksRozmiarLiter); err != nil {
		return err
	}
	return sprawdzKolor("kolor", f.Kolor)
}

func (t tekst) obrys() (Obrys, error) {
	rog, err := czytajPunkt(t.X, t.Y)
	if err != nil {
		return Obrys{}, err
	}
	if err := wZakresie("szerokość", t.Szerokosc, 1, maksBokTekstu); err != nil {
		return Obrys{}, err
	}
	if err := wZakresie("wysokość", t.Wysokosc, 1, maksBokTekstu); err != nil {
		return Obrys{}, err
	}
	o := Obrys{X0: rog.X, Y0: rog.Y, X1: rog.X + t.Szerokosc, Y1: rog.Y + t.Wysokosc}
	return o.powiekszony(t.wystaje()), sprawdzPunkt(o.X1, o.Y1)
}

// wystaje mówi, jak daleko poza prostokąt mogą sięgać litery, np. ogonek „j” na początku wiersza.
func (t tekst) wystaje() int64 {
	var najwiekszy int64
	for _, f := range t.Fragmenty {
		najwiekszy = max(najwiekszy, f.Rozmiar)
	}
	return (najwiekszy + czescWystajaca - 1) / czescWystajaca
}
