// Testy przesuwania elementów: co się zmienia, co zostaje i kiedy cała lista jest odrzucana.

package magazyn

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"uuid"
)

// kreskaO ma punkt początkowy w (100, 200), podaną liczbę przesunięć i obrys, który wystaje o 20 z każdej strony.
func kreskaO(przesuniec int) Element {
	przesuniecia := strings.TrimSuffix(strings.Repeat("[1,-1,500],", przesuniec), ",")
	return Element{
		ID:     uuid.NewV4(),
		Rodzaj: "kreska",
		Obrys:  Obrys{X0: 80, Y0: 180, X1: 120, Y1: 220},
		Wyglad: json.RawMessage(fmt.Sprintf(`{"x":100,"y":200,"przesuniecia":[%s],"kolor":"#ff0000"}`, przesuniecia)),
	}
}

func dodania(elementy ...Element) (zmiany []Zmiana) {
	for _, e := range elementy {
		zmiany = append(zmiany, Zmiana{Operacja: Dodaj, Element: e})
	}
	return zmiany
}

func przesuniecia(miejsce Punkt, elementy ...Element) []Zmiana {
	zmiany := operacje(Przesun, elementy...)
	for i := range zmiany {
		zmiany[i].Miejsce = miejsce
	}
	return zmiany
}

func TestPrzesuniecieZmieniaTylkoPolozenie(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	const ola, kuba = 1, 2
	dol, gora := kreskaO(2), kreskaO(2)
	zapiszListy(t, m, listaOsoby(id, ola, dodania(dol, gora)...))
	chce := zawartosc(t, m, id)[dol.ID]

	zapis, err := m.Zapisz(t.Context(), listaOsoby(id, kuba, przesuniecia(Punkt{X: bokKawalka + 50, Y: -300}, dol)...))
	if err != nil {
		t.Fatal(err)
	}

	chce.Obrys = Obrys{X0: bokKawalka + 30, Y0: -320, X1: bokKawalka + 70, Y1: -280}
	chce.Wyglad = json.RawMessage(`{"x":10290,"y":-300,"przesuniecia":[[1,-1,500],[1,-1,500]],"kolor":"#ff0000"}`)
	chce.Wersja = zapis.Wersja
	skutek := Skutek{Kolejnosc: chce.Kolejnosc, Kawalki: []string{"0,0", "1,-1"}, ZBazy: &chce}
	if !reflect.DeepEqual(zapis.Skutki, []Skutek{skutek}) {
		t.Errorf("skutki %+v, a miał być %+v", zapis.Skutki, skutek)
	}
	o, err := m.CzytajKawalek(t.Context(), id, Kawalek{X: 1, Y: -1}, Postep{})
	if err != nil || !reflect.DeepEqual(o.Elementy, []Element{chce}) {
		t.Errorf("w nowym kawałku %+v (błąd %v), a miało być %+v", o.Elementy, err, chce)
	}
	if stary := zawartosc(t, m, id); len(stary) != 1 || stary[gora.ID].ID != gora.ID {
		t.Errorf("w starym kawałku %+v, a miała zostać tylko druga kreska", stary)
	}
}

func TestPrzesunieciePomijaElementyKtorychNieMa(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id, inna := DodajTablice(t, m), DodajTablice(t, m)
	jest, usuniety, obcy := kreskaO(1), kreskaO(1), kreskaO(1)
	zapiszListy(t, m,
		listaOsoby(id, 1, dodania(jest, usuniety)...), listaOsoby(id, 1, operacje(Usun, usuniety)...),
		listaOsoby(inna, 1, dodania(obcy)...))
	przed := zawartosc(t, m, inna)

	zapis, err := m.Zapisz(t.Context(), listaOsoby(id, 1, przesuniecia(Punkt{X: 500, Y: 500}, usuniety, obcy, jest)...))

	if err != nil || len(zapis.Skutki) != 3 || !reflect.DeepEqual(zapis.Skutki[:2], []Skutek{{}, {}}) || zapis.Skutki[2].ZBazy == nil {
		t.Errorf("skutki %+v i błąd %v, a miał się przesunąć tylko ostatni", zapis.Skutki, err)
	}
	if po := zawartosc(t, m, id); len(po) != 1 || po[jest.ID].Obrys.X0 != 480 {
		t.Errorf("na tablicy jest %+v, a miała być jedna przesunięta kreska", po)
	}
	if po := zawartosc(t, m, inna); !reflect.DeepEqual(po, przed) {
		t.Errorf("element innej tablicy zmienił się z %+v na %+v", przed, po)
	}
}

func TestPrzesuniecieZapisujeSieWCalosciAlboWcale(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	var zwykle, ciezkie, rozlegle []Element
	for range 500 {
		zwykle = append(zwykle, kreskaO(40))
	}
	for range 11 { // po około 50 KB, więc dziesięć to jeszcze nie jest za dużo
		ciezkie = append(ciezkie, kreskaO(4600))
	}
	for range maksWpisow/maksKawalkow/2 + 1 {
		e := duzyElement(uuid.NewV4(), 0)
		e.Wyglad = json.RawMessage(`{"x":0,"y":0}`)
		rozlegle = append(rozlegle, e)
	}
	zapiszListy(t, m, listaOsoby(id, 1, dodania(zwykle...)...))
	zapiszListy(t, m, listaOsoby(id, 1, dodania(ciezkie...)...))
	zapiszListy(t, m, listaOsoby(id, 1, dodania(rozlegle...)...))
	const maks = MaksWspolrzedna
	zaGranica := kreskaO(1)
	zaGranica.Obrys.X1 = maks + 1

	for nazwa, p := range map[string]struct {
		zmiany []Zmiana
		chce   error
	}{
		"500 zwykłych kresek":    {przesuniecia(Punkt{X: 300, Y: 300}, zwykle...), nil},
		"najwięcej bajtów":       {przesuniecia(Punkt{X: 300, Y: 300}, ciezkie[:10]...), nil},
		"za dużo bajtów":         {przesuniecia(Punkt{X: 400, Y: 400}, ciezkie...), ErrZaDuzaLista},
		"za dużo wpisów":         {przesuniecia(Punkt{X: 8 * bokKawalka}, rozlegle...), ErrZaDuzaLista},
		"obrys tuż przy granicy": {przesuniecia(Punkt{X: maks - 20, Y: 20 - maks}, zwykle[0]), nil},
		"dodany za granicą":      {dodania(zaGranica), ErrPozaTablica},
		"ostatni za granicą":     {append(przesuniecia(Punkt{X: 400}, zwykle[1:]...), przesuniecia(Punkt{Y: maks - 19}, zwykle[0])...), ErrPozaTablica},
	} {
		przed := wszystkieElementy(t, m)
		if _, err := m.Zapisz(t.Context(), listaOsoby(id, 1, p.zmiany...)); !errors.Is(err, p.chce) {
			t.Errorf("%s: błąd %v, a miał być %v", nazwa, err, p.chce)
		}
		if zmienilo := !reflect.DeepEqual(wszystkieElementy(t, m), przed); zmienilo != (p.chce == nil) {
			t.Errorf("%s: zmiana w bazie %t przy błędzie %v", nazwa, zmienilo, p.chce)
		}
	}
}

// wszystkieElementy podaje obrys i wersję każdego elementu w bazie.
func wszystkieElementy(t *testing.T, m *Magazyn) map[string]Element {
	t.Helper()
	elementy := map[string]Element{}
	err := poWierszach(t.Context(), m.odczyt, func(wiersz *sql.Rows) (bool, error) {
		var id string
		var e Element
		err := wiersz.Scan(&id, &e.Obrys.X0, &e.Obrys.Y0, &e.Obrys.X1, &e.Obrys.Y1, &e.Wersja)
		elementy[id] = e
		return true, err
	}, "SELECT id, x0, y0, x1, y1, wersja FROM elementy")
	if err != nil {
		t.Fatal(err)
	}
	return elementy
}
