// Testy obrazu: obrys, skrót dla bazy, to, co trafia do zapisu, i granice pól.

package protokol

import (
	"fmt"
	"strings"
	"testing"
)

var skrotObrazu = strings.Repeat("0a", 32)

func obrazJSON(skrot string, x, szerokosc, wysokosc int64) []byte {
	return fmt.Appendf(nil, `{"skrot":%q,"x":%d,"y":-20,"szerokosc":%d,"wysokosc":%d,"obce":1}`, skrot, x, szerokosc, wysokosc)
}

func TestObrazMaObrysISkrotAWygladTylkoZnanePola(t *testing.T) {
	obrys, wyglad, skrot, err := czytajObraz(obrazJSON(skrotObrazu, 10, 300, 200))
	if err != nil {
		t.Fatal(err)
	}
	if chce := (Obrys{X0: 10, Y0: -20, X1: 310, Y1: 180}); obrys != chce || skrot != skrotObrazu {
		t.Errorf("obrys %+v i skrót %s, a miał być %+v i %s", obrys, skrot, chce, skrotObrazu)
	}
	chce := `{"skrot":"` + skrotObrazu + `","x":10,"y":-20,"szerokosc":300,"wysokosc":200}`
	if string(wyglad) != chce {
		t.Errorf("wygląd %s, a miał być %s", wyglad, chce)
	}
}

func TestGraniceObrazu(t *testing.T) {
	for nazwa, p := range map[string]struct {
		dane   []byte
		dobrze bool
	}{
		"najmniejszy":            {obrazJSON(skrotObrazu, 0, 1, 1), true},
		"największy":             {obrazJSON(skrotObrazu, 0, maksBokObrazu, maksBokObrazu), true},
		"za szeroki":             {obrazJSON(skrotObrazu, 0, maksBokObrazu+1, 1), false},
		"za wysoki":              {obrazJSON(skrotObrazu, 0, 1, maksBokObrazu+1), false},
		"bez wysokości":          {[]byte(`{"skrot":"` + skrotObrazu + `","x":0,"y":0,"szerokosc":1}`), false},
		"ujemna szerokość":       {obrazJSON(skrotObrazu, 0, -1, 1), false},
		"x poza tablicą":         {obrazJSON(skrotObrazu, MaksWspolrzedna+1, 1, 1), false},
		"bez x":                  {[]byte(`{"skrot":"` + skrotObrazu + `","y":0,"szerokosc":1,"wysokosc":1}`), false},
		"bez skrótu":             {obrazJSON("", 0, 1, 1), false},
		"skrót wielkimi":         {obrazJSON(strings.ToUpper(skrotObrazu), 0, 1, 1), false},
		"skrót z nową linią":     {obrazJSON(skrotObrazu+"\n", 0, 1, 1), false},
		"ścieżka zamiast skrótu": {obrazJSON("../kreda.db", 0, 1, 1), false},
	} {
		if _, _, _, err := czytajObraz(p.dane); (err == nil) != p.dobrze {
			t.Errorf("%s: błąd %v", nazwa, err)
		}
	}
}
