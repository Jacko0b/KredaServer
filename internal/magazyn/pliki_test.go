// Testy wpisów o plikach: ile zajmują razem i który element może pokazać obraz.

package magazyn

import (
	"encoding/json"
	"errors"
	"testing"
	"uuid"
)

func dodajPlik(t *testing.T, m *Magazyn, tablica uuid.UUID, p Plik) {
	t.Helper()
	if err := m.DodajPlik(t.Context(), tablica, p); err != nil {
		t.Fatal(err)
	}
}

func TestPlikNaDwochTablicachZajmujeMiejsceRaz(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	pierwsza, druga := DodajTablice(t, m), DodajTablice(t, m)
	duzy := Plik{Skrot: "duzy", Typ: "image/png", Bajty: 1_000_000}
	dodajPlik(t, m, pierwsza, duzy)
	dodajPlik(t, m, pierwsza, duzy)
	dodajPlik(t, m, druga, duzy)
	dodajPlik(t, m, druga, Plik{Skrot: "maly", Typ: "image/gif", Bajty: 10})

	if bajty, err := m.MiejscePlikow(t.Context()); err != nil || bajty != 1_000_000+4096 {
		t.Errorf("zajęte %d (błąd %v), a miało być 1004096", bajty, err)
	}
	if typ, err := m.TypPliku(t.Context(), druga, "duzy"); err != nil || typ != "image/png" {
		t.Errorf("typ %q i błąd %v", typ, err)
	}
	if _, err := m.TypPliku(t.Context(), pierwsza, "maly"); !errors.Is(err, ErrBrak) {
		t.Errorf("plik z innej tablicy: błąd %v, a miał być ErrBrak", err)
	}
}

func TestElementPokazujeTylkoObrazTejTablicy(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	tutaj, gdzieIndziej := DodajTablice(t, m), DodajTablice(t, m)
	dodajPlik(t, m, tutaj, Plik{Skrot: "tutaj", Typ: "image/png", Bajty: 1})
	dodajPlik(t, m, gdzieIndziej, Plik{Skrot: "obcy", Typ: "image/png", Bajty: 1})
	obraz := func(id uuid.UUID, skrot string) Element {
		return Element{ID: id, Rodzaj: "obraz", Obrys: Obrys{X1: 10, Y1: 10}, Wyglad: json.RawMessage(`{"x":0,"y":0}`), Obraz: skrot}
	}
	jest := uuid.NewV4()
	zapiszListy(t, m, listaOsoby(tutaj, 1, dodania(obraz(jest, "tutaj"))...))

	for nazwa, zmiana := range map[string]Zmiana{
		"dodanie": {Operacja: Dodaj, Element: obraz(uuid.NewV4(), "obcy")},
		"zmiana":  {Operacja: Zmien, Element: obraz(jest, "obcy")},
	} {
		if _, err := m.Zapisz(t.Context(), listaOsoby(tutaj, 1, zmiana)); !errors.Is(err, ErrBrakObrazu) {
			t.Errorf("%s: błąd %v, a miał być ErrBrakObrazu", nazwa, err)
		}
	}
	if po := zawartosc(t, m, tutaj); len(po) != 1 || po[jest].Wersja != 1 {
		t.Errorf("na tablicy jest %+v, a miał być tylko pierwszy obraz bez zmian", po)
	}
}
