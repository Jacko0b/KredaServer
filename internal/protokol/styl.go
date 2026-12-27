// Styl linii: kolor, grubość i krycie, wspólne dla kreski i kształtu.

package protokol

import (
	"errors"
	"regexp"
)

const (
	maksGrubosc = 1000 // w dziesiątych częściach jednostki
	maksKrycie  = 100
)

var wzorKoloru = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type styl struct {
	Kolor   string `json:"kolor"`
	Grubosc int64  `json:"grubosc"`
	Krycie  int64  `json:"krycie"`
}

func (s styl) sprawdz() error {
	if !wzorKoloru.MatchString(s.Kolor) {
		return errors.New("kolor musi mieć postać #rrggbb")
	}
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
