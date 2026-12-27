// Testy przypięć strzałki: co trafia do zapisu i jakie przypięcie odrzuca całą strzałkę.

package protokol

import (
	"reflect"
	"strings"
	"testing"
	"uuid"
)

const idCelu = "5c60f693-bef5-4e01-9d3b-a5e2f4c1b0d7"

func przypieta(przypiecia string) []byte {
	return []byte(strings.Replace(poprawnaStrzalka, "{", `{"przypiecia":`+przypiecia+`,`, 1))
}

func TestPrzypieciaStrzalkiSaPozaWygladem(t *testing.T) {
	cel := uuid.MustParse(idCelu)
	for dane, chce := range map[string]Przypiecia{
		`{}`: {},
		`{"koniec":{"element":"` + idCelu + `","x":1,"y":0.25}}`: {"koniec": {Element: cel, X: 1, Y: 0.25}},
		`{"poczatek":{"element":"` + idCelu + `","x":0,"y":0},"koniec":{"element":"` + idCelu + `","x":0.5,"y":1}}`: {
			"poczatek": {Element: cel}, "koniec": {Element: cel, X: 0.5, Y: 1},
		},
	} {
		_, wyglad, przypiecia, err := czytajStrzalke(przypieta(dane))
		if err != nil || !reflect.DeepEqual(przypiecia, chce) {
			t.Errorf("%s: przypięcia %v (błąd %v), a miały być %v", dane, przypiecia, err, chce)
		}
		if string(wyglad) != poprawnaStrzalka {
			t.Errorf("%s: wygląd %s, a miał być bez przypięć", dane, wyglad)
		}
	}
}

func TestZlePrzypiecieOdrzucaStrzalke(t *testing.T) {
	for nazwa, koniec := range map[string]string{
		"bez elementu":       `{"x":0,"y":0}`,
		"zły identyfikator":  `{"element":"kolo","x":0,"y":0}`,
		"bez x":              `{"element":"` + idCelu + `","y":0}`,
		"y null":             `{"element":"` + idCelu + `","x":0,"y":null}`,
		"x poniżej zera":     `{"element":"` + idCelu + `","x":-0.001,"y":0}`,
		"y powyżej jedynki":  `{"element":"` + idCelu + `","x":0,"y":1.001}`,
		"y poza liczbami":    `{"element":"` + idCelu + `","x":0,"y":1e999}`,
		"tekst zamiast pola": `"koniec"`,
	} {
		if _, _, _, err := czytajStrzalke(przypieta(`{"koniec":` + koniec + `}`)); err == nil {
			t.Errorf("%s: strzałka przeszła, a miała być odrzucona", nazwa)
		}
	}
}
