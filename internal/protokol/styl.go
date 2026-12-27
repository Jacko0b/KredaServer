// Styl linii: kolor, grubość i krycie, wspólne dla kreski i kształtu, który może być też bez koloru linii.

package protokol

import (
	"fmt"
	"regexp"
)

const (
	maksGrubosc = 1000 // w dziesiątych częściach jednostki
	maksKrycie  = 100
)

var wzorKoloru = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type styl struct {
	Kolor   string `json:"kolor,omitempty"`
	Grubosc int64  `json:"grubosc"`
	Krycie  int64  `json:"krycie"`
}

// sprawdz wymaga koloru. Kształt, który może go nie mieć, sprawdza kolory sam.
func (s styl) sprawdz() error {
	if err := sprawdzKolor("kolor", s.Kolor); err != nil {
		return err
	}
	return s.sprawdzLinie()
}

func sprawdzKolor(pole, kolor string) error {
	if !wzorKoloru.MatchString(kolor) {
		return fmt.Errorf("%s musi mieć postać #rrggbb", pole)
	}
	return nil
}

func (s styl) sprawdzLinie() error {
	if err := wZakresie("grubość", s.Grubosc, 1, maksGrubosc); err != nil {
		return err
	}
	return wZakresie("krycie", s.Krycie, 1, maksKrycie)
}

// zGruboscia powiększa obrys środka linii, bo linia wystaje poza niego o połowę grubości.
func (s styl) zGruboscia(o Obrys) Obrys {
	polowa := (s.Grubosc + 1) / 2
	return Obrys{X0: o.X0 - polowa, Y0: o.Y0 - polowa, X1: o.X1 + polowa, Y1: o.Y1 + polowa}
}
