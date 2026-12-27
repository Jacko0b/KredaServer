// Styl linii: kolor, grubość i krycie, wspólne dla kreski, kształtu i strzałki.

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
	return o.powiekszony((s.Grubosc + 1) / 2)
}
