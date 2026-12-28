// Testy tekstu: obrys, to, co trafia do zapisu, i granice pól.

package protokol

import (
	"fmt"
	"strings"
	"testing"
)

const poprawnyTekst = `{"x":10,"y":-20,"szerokosc":300,"wysokosc":324,"fragmenty":[{"tekst":"Zażółć 😀\nabc","rozmiar":241,"kolor":"#000000"}]}`

func TestTekstMaObrysZMarginesemNaLiteryAWygladTylkoZnanePola(t *testing.T) {
	obrys, wyglad, err := czytajTekst([]byte(strings.ReplaceAll(poprawnyTekst, `{"`, `{"obce":1,"`)))
	if err != nil {
		t.Fatal(err)
	}
	if chce := (Obrys{X0: -15, Y0: -45, X1: 335, Y1: 329}); obrys != chce {
		t.Errorf("obrys %+v, a miał być %+v", obrys, chce)
	}
	if string(wyglad) != poprawnyTekst {
		t.Errorf("wygląd %s, a miał być %s", wyglad, poprawnyTekst)
	}
}

func TestGraniceTekstu(t *testing.T) {
	const tresc, fragmenty = `"Zażółć 😀\nabc"`, `[{"tekst":"Zażółć 😀\nabc","rozmiar":241,"kolor":"#000000"}]`
	kilka := func(teksty ...string) string {
		var lista []string
		for _, tekst := range teksty {
			lista = append(lista, fmt.Sprintf(`{"tekst":%q,"rozmiar":240,"kolor":"#000000"}`, tekst))
		}
		return "[" + strings.Join(lista, ",") + "]"
	}
	powtorzone := func(ile int) []string { return strings.Split(strings.Repeat("a", ile), "") }
	for nazwa, p := range map[string]struct {
		bylo, jest string
		dobrze     bool
	}{
		"10 000 emoji":              {tresc, `"` + strings.Repeat("😀", maksZnakow) + `"`, true},
		"o znak za długi":           {fragmenty, kilka(strings.Repeat("a", maksZnakow/2), strings.Repeat("a", maksZnakow/2+1)), false},
		"500 fragmentów":            {fragmenty, kilka(powtorzone(maksFragmentow)...), true},
		"501 fragmentów":            {fragmenty, kilka(powtorzone(maksFragmentow + 1)...), false},
		"bez fragmentów":            {fragmenty, `[]`, false},
		"fragmenty null":            {fragmenty, `null`, false},
		"pusty fragment":            {fragmenty, kilka("a", ""), false},
		"spacja obok liter":         {fragmenty, kilka(" ", "a"), true},
		"same białe znaki":          {fragmenty, kilka(" ", "\n\u00a0"), false},
		"znak sterujący":            {tresc, `"a\u0007"`, false},
		"tabulator":                 {tresc, `"a\tb"`, false},
		"znak sterujący z C1":       {tresc, `"a\u0085b"`, false},
		"największe litery":         {`241`, `100000`, true},
		"za duże litery":            {`241`, `100001`, false},
		"litery bez rozmiaru":       {`"rozmiar":241,`, ``, false},
		"zły kolor":                 {`"#000000"`, `"red"`, false},
		"bez szerokości":            {`"szerokosc":300,`, ``, false},
		"zerowa wysokość":           {`"wysokosc":324`, `"wysokosc":0`, false},
		"za wysoki":                 {`"wysokosc":324`, `"wysokosc":2000000001`, false},
		"prawy brzeg poza tablicą":  {`"szerokosc":300`, `"szerokosc":999999991`, false},
		"bez x":                     {`"x":10,`, ``, false},
		"przepełnienie szerokością": {`"szerokosc":300`, `"szerokosc":9223372036854775807`, false},
	} {
		if !strings.Contains(poprawnyTekst, p.bylo) {
			t.Fatalf("%s: w poprawnym tekście nie ma %s", nazwa, p.bylo)
		}
		if _, _, err := czytajTekst([]byte(strings.Replace(poprawnyTekst, p.bylo, p.jest, 1))); (err == nil) != p.dobrze {
			t.Errorf("%s: błąd %v", nazwa, err)
		}
	}
}
