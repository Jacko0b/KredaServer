// Testy strzałki: obrys z grotem i bez niego, to, co trafia do zapisu, i granice pól.

package protokol

import (
	"fmt"
	"strings"
	"testing"
)

const poprawnaStrzalka = `{"x":10,"y":-20,"dx":-300,"dy":40,"groty":"koniec","kolor":"#f76c00","grubosc":5,"krycie":100}`

func TestStrzalkaMaObrysZGrotemAWygladTylkoZnanePola(t *testing.T) {
	obrys, wyglad, _, err := czytajStrzalke([]byte(strings.Replace(poprawnaStrzalka, "{", `{"obce":1,`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	// Grot ma bok 75, więc obrys sięga o 38 dalej niż końce.
	if chce := (Obrys{X0: -328, Y0: -58, X1: 48, Y1: 58}); obrys != chce {
		t.Errorf("obrys %+v, a miał być %+v", obrys, chce)
	}
	if string(wyglad) != poprawnaStrzalka {
		t.Errorf("wygląd %s, a miał być %s", wyglad, poprawnaStrzalka)
	}
}

func TestStrzalkaBezGrotowMaObrysJakLinia(t *testing.T) {
	obrys, _, _, err := czytajStrzalke([]byte(strings.Replace(poprawnaStrzalka, "koniec", "brak", 1)))
	if chce := (Obrys{X0: -293, Y0: -23, X1: 13, Y1: 23}); err != nil || obrys != chce {
		t.Errorf("obrys %+v (błąd %v), a miał być %+v", obrys, err, chce)
	}
}

func TestGraniceStrzalki(t *testing.T) {
	polozona := func(x, y, dx, dy int64) string {
		return fmt.Sprintf(`"x":%d,"y":%d,"dx":%d,"dy":%d`, x, y, dx, dy)
	}
	const maks = MaksWspolrzedna
	byla := polozona(10, -20, -300, 40)
	for nazwa, p := range map[string]struct {
		bylo, jest string
		dobrze     bool
	}{
		"grot na początku":          {`"koniec"`, `"poczatek"`, true},
		"dwa groty":                 {`"koniec"`, `"oba"`, true},
		"nieznane groty":            {`"koniec"`, `"srodek"`, false},
		"bez grotów w danych":       {`"groty":"koniec",`, ``, false},
		"zerowa długość":            {byla, polozona(10, -20, 0, 0), true},
		"przez całą tablicę":        {byla, polozona(maks, -maks, -2*maks, 2*maks), true},
		"koniec za prawym brzegiem": {byla, polozona(1, 0, maks, 0), false},
		"koniec za lewym brzegiem":  {byla, polozona(-1, 0, -maks, 0), false},
		"koniec za dolnym brzegiem": {byla, polozona(0, 1, 0, maks), false},
		"początek poza tablicą":     {byla, polozona(maks+1, 0, -1, 0), false},
		"przepełnienie dx":          {`"dx":-300`, `"dx":9223372036854775807`, false},
		"przepełnienie dy":          {`"dy":40`, `"dy":-9223372036854775808`, false},
		"bez x":                     {`"x":10,`, ``, false},
		"bez dx":                    {`"dx":-300,`, ``, false},
		"dy null":                   {`"dy":40`, `"dy":null`, false},
		"zły kolor":                 {`"#f76c00"`, `"red"`, false},
		"bez grubości":              {`"grubosc":5,`, ``, false},
	} {
		if !strings.Contains(poprawnaStrzalka, p.bylo) {
			t.Fatalf("%s: w poprawnej strzałce nie ma %s", nazwa, p.bylo)
		}
		if _, _, _, err := czytajStrzalke([]byte(strings.Replace(poprawnaStrzalka, p.bylo, p.jest, 1))); (err == nil) != p.dobrze {
			t.Errorf("%s: błąd %v", nazwa, err)
		}
	}
}
