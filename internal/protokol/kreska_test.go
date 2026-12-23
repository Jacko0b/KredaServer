// Testy kreski od środka: obrys, granice limitów i to, co trafia do zapisu.

package protokol

import (
	"fmt"
	"strings"
	"testing"
)

func kreskaJSON(x int64, przesuniecia string) []byte {
	return fmt.Appendf(nil, `{"x":%d,"y":0,"przesuniecia":[%s],"kolor":"#f76c00","grubosc":5,"krycie":100,"obce":1}`, x, przesuniecia)
}

func TestObrysObejmujePunktyIGrubosc(t *testing.T) {
	for przesuniecia, chce := range map[string]Obrys{
		"":                     {X0: 97, Y0: -3, X1: 103, Y1: 3},
		"[-200,10],[50,-40,7]": {X0: -103, Y0: -33, X1: 103, Y1: 13},
	} {
		obrys, _, err := czytajKreske(kreskaJSON(100, przesuniecia))
		if err != nil || obrys != chce {
			t.Errorf("[%s]: obrys %+v i błąd %v, a miał być %+v", przesuniecia, obrys, err, chce)
		}
	}
}

func TestWygladMaTylkoZnanePola(t *testing.T) {
	_, wyglad, err := czytajKreske(kreskaJSON(1, "[2,3],[4,5,6]"))
	chce := `{"x":1,"y":0,"przesuniecia":[[2,3],[4,5,6]],"kolor":"#f76c00","grubosc":5,"krycie":100}`
	if err != nil || string(wyglad) != chce {
		t.Errorf("wygląd %s i błąd %v, a miał być %s", wyglad, err, chce)
	}
}

func TestGraniceKreski(t *testing.T) {
	punkty := func(ile int) string { return strings.TrimSuffix(strings.Repeat("[1,1],", ile), ",") }
	for nazwa, p := range map[string]struct {
		dane   []byte
		dobrze bool
	}{
		"najdłuższa":           {kreskaJSON(0, punkty(maksPrzesuniec)), true},
		"o punkt za długa":     {kreskaJSON(0, punkty(maksPrzesuniec+1)), false},
		"do krawędzi":          {kreskaJSON(maksWspolrzedna-1, "[1,0]"), true},
		"za krawędź":           {kreskaJSON(maksWspolrzedna-1, "[1,0],[1,0]"), false},
		"przepełnienie liczby": {kreskaJSON(maksWspolrzedna, "[9223372036854775807,0]"), false},
		"bez przesunięć":       {[]byte(`{"x":0,"y":0,"kolor":"#f76c00","grubosc":5,"krycie":100}`), false},
		"bez x":                {[]byte(`{"y":0,"przesuniecia":[],"kolor":"#f76c00","grubosc":5,"krycie":100}`), false},
		"y równe null":         {[]byte(`{"x":0,"y":null,"przesuniecia":[],"kolor":"#f76c00","grubosc":5,"krycie":100}`), false},
		"null w przesunięciu":  {kreskaJSON(0, "[1,null]"), false},
		"null zamiast nacisku": {kreskaJSON(0, "[1,1,null]"), false},
	} {
		if _, _, err := czytajKreske(p.dane); (err == nil) != p.dobrze {
			t.Errorf("%s: błąd %v", nazwa, err)
		}
	}
}
