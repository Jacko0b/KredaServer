// Testy kształtu: obrys, wypełnienie, to, co trafia do zapisu, i granice pól.

package protokol

import (
	"fmt"
	"strings"
	"testing"
)

const poprawnyKsztalt = `{"figura":"kolo","x":10,"y":-20,"szerokosc":300,"wysokosc":0,"kolor":"#f76c00","grubosc":5,"krycie":100}`

func TestKsztaltMaObrysZGrubosciaAWygladTylkoZnanePola(t *testing.T) {
	obrys, wyglad, err := czytajKsztalt([]byte(strings.Replace(poprawnyKsztalt, "{", `{"obce":1,`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if chce := (Obrys{X0: 7, Y0: -23, X1: 313, Y1: -17}); obrys != chce {
		t.Errorf("obrys %+v, a miał być %+v", obrys, chce)
	}
	if string(wyglad) != poprawnyKsztalt {
		t.Errorf("wygląd %s, a miał być %s", wyglad, poprawnyKsztalt)
	}
}

func TestKsztaltBezObrysuMaWaskiBrzegIDawnaGrubosc(t *testing.T) {
	const wypelniony = `{"figura":"kolo","x":10,"y":-20,"szerokosc":300,"wysokosc":0,"grubosc":200,"krycie":100,"wypelnienie":"#99b3ff"}`
	obrys, wyglad, err := czytajKsztalt([]byte(wypelniony))
	if err != nil {
		t.Fatal(err)
	}
	if chce := (Obrys{X0: 5, Y0: -25, X1: 315, Y1: -15}); obrys != chce {
		t.Errorf("obrys %+v, a miał być %+v", obrys, chce)
	}
	if string(wyglad) != wypelniony {
		t.Errorf("wygląd %s, a miał być %s", wyglad, wypelniony)
	}
}

func TestGraniceKsztaltu(t *testing.T) {
	polozony := func(x, y, szerokosc, wysokosc int64) string {
		return fmt.Sprintf(`"x":%d,"y":%d,"szerokosc":%d,"wysokosc":%d`, x, y, szerokosc, wysokosc)
	}
	const maks = MaksWspolrzedna
	for nazwa, p := range map[string]struct {
		bylo, jest string
		dobrze     bool
	}{
		"prostokąt":              {`"kolo"`, `"prostokat"`, true},
		"nieznana figura":        {`"kolo"`, `"trojkat"`, false},
		"bez figury":             {`"figura":"kolo",`, ``, false},
		"na całą tablicę":        {polozony(10, -20, 300, 0), polozony(-maks, -maks, 2*maks, 2*maks), true},
		"za szeroki":             {polozony(10, -20, 300, 0), polozony(-maks, 0, 2*maks+1, 0), false},
		"za wysoki":              {polozony(10, -20, 300, 0), polozony(0, -maks, 0, 2*maks+1), false},
		"prawy bok poza tablicą": {polozony(10, -20, 300, 0), polozony(1, 0, maks, 0), false},
		"dolny bok poza tablicą": {polozony(10, -20, 300, 0), polozony(0, 1, 0, maks), false},
		"przepełnienie liczby":   {`"szerokosc":300`, `"szerokosc":9223372036854775807`, false},
		"ujemna szerokość":       {`"szerokosc":300`, `"szerokosc":-1`, false},
		"ujemna wysokość":        {`"wysokosc":0`, `"wysokosc":-1`, false},
		"bez szerokości":         {`"szerokosc":300,`, ``, false},
		"wysokość null":          {`"wysokosc":0`, `"wysokosc":null`, false},
		"bez x":                  {`"x":10,`, ``, false},
		"zły kolor":              {`"#f76c00"`, `"red"`, false},
		"obrys i wypełnienie":    {`"krycie":100`, `"krycie":100,"wypelnienie":"#99b3ff"`, true},
		"samo wypełnienie":       {`"kolor":"#f76c00"`, `"wypelnienie":"#99b3ff"`, true},
		"bez obu kolorów":        {`"kolor":"#f76c00",`, ``, false},
		"złe wypełnienie":        {`"krycie":100`, `"krycie":100,"wypelnienie":"red"`, false},
		"bez grubości":           {`"grubosc":5,`, ``, false},
		"za duże krycie":         {`"krycie":100`, `"krycie":101`, false},
	} {
		if !strings.Contains(poprawnyKsztalt, p.bylo) {
			t.Fatalf("%s: w poprawnym kształcie nie ma %s", nazwa, p.bylo)
		}
		if _, _, err := czytajKsztalt([]byte(strings.Replace(poprawnyKsztalt, p.bylo, p.jest, 1))); (err == nil) != p.dobrze {
			t.Errorf("%s: błąd %v", nazwa, err)
		}
	}
}
