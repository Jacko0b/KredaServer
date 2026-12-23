// Testy podziału na kawałki na granicach, gdzie najłatwiej pomylić się o jeden.

package magazyn

import (
	"slices"
	"testing"
)

func TestKawalkiObrysu(t *testing.T) {
	for nazwa, p := range map[string]struct {
		obrys Obrys
		chce  []string
	}{
		"ostatni punkt kawałka":     {Obrys{0, 0, bokKawalka - 1, bokKawalka - 1}, []string{"0,0"}},
		"pierwszy punkt następnego": {Obrys{bokKawalka - 1, 0, bokKawalka, 0}, []string{"0,0", "1,0"}},
		"po obu stronach środka":    {Obrys{-1, -1, 0, 0}, []string{"-1,-1", "-1,0", "0,-1", "0,0"}},
		"cały ujemny kawałek":       {Obrys{-bokKawalka, 0, -1, 0}, []string{"-1,0"}},
		"następny ujemny":           {Obrys{-bokKawalka - 1, 0, -bokKawalka, 0}, []string{"-2,0", "-1,0"}},
		"65 kawałków":               {Obrys{0, 0, 64 * bokKawalka, 0}, []string{wszystkieKawalki}},
	} {
		if jest := p.obrys.kawalki(); !slices.Equal(jest, p.chce) {
			t.Errorf("%s: %v, a miało być %v", nazwa, jest, p.chce)
		}
	}
}
