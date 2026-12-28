// Testy wpisów o plikach: ile zajmują razem, kto może użyć pliku ponownie i który element może pokazać obraz.

package magazyn

import (
	"database/sql"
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

// osobaZTablica zwraca numer konta i jego własną tablicę.
func osobaZTablica(t *testing.T, m *Magazyn) (int64, uuid.UUID) {
	t.Helper()
	konto := dodajKonto(t, m).ID
	return konto, tablicaOsoby(t, m, konto)
}

func tablicaOsoby(t *testing.T, m *Magazyn, konto int64) uuid.UUID {
	t.Helper()
	id := uuid.NewV4()
	if err := m.DodajTablice(t.Context(), id, konto); err != nil {
		t.Fatal(err)
	}
	return id
}

func dolacz(t *testing.T, m *Magazyn, tablica uuid.UUID, konto int64) {
	t.Helper()
	err := wTransakcji(t.Context(), m.zapis, func(tx *sql.Tx) error {
		return wstawCzlonka(t.Context(), tx, tablica, konto, Czlonek)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPlikuUzywaTylkoOsobaZDostepem(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	ola, tablicaOli := osobaZTablica(t, m)
	iza, tablicaIzy := osobaZTablica(t, m)
	dodajPlik(t, m, tablicaOli, Plik{Skrot: "plik", Typ: "image/png", Bajty: 5000})

	if _, err := m.UzyjPliku(t.Context(), tablicaIzy, iza, "plik", ""); !errors.Is(err, ErrBrak) {
		t.Errorf("osoba bez dostępu: błąd %v, a miał być ErrBrak", err)
	}
	if _, err := m.TypPliku(t.Context(), tablicaIzy, "plik"); !errors.Is(err, ErrBrak) {
		t.Errorf("tablica osoby bez dostępu: błąd %v, a miał być ErrBrak", err)
	}
	druga := tablicaOsoby(t, m, ola)
	if skrot, err := m.UzyjPliku(t.Context(), druga, ola, "plik", ""); err != nil || skrot != "plik" {
		t.Errorf("osoba z dostępem: skrót %q i błąd %v", skrot, err)
	}
	if typ, err := m.TypPliku(t.Context(), druga, "plik"); err != nil || typ != "image/png" {
		t.Errorf("na drugiej tablicy: typ %q i błąd %v", typ, err)
	}
	if bajty, err := m.MiejscePlikow(t.Context()); err != nil || bajty != 5000 {
		t.Errorf("zajęte %d (błąd %v), a miało być 5000", bajty, err)
	}
}

func TestOryginalSluzyTylkoOsobieKtoraGoPodala(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	ola, tablicaOli := osobaZTablica(t, m)
	kuba, tablicaKuby := osobaZTablica(t, m)
	wspolna := tablicaOsoby(t, m, ola)
	dolacz(t, m, wspolna, kuba)
	dodajPlik(t, m, wspolna, Plik{Skrot: "wspolny", Typ: "image/png", Bajty: 1})
	dodajPlik(t, m, tablicaOli, Plik{Skrot: "nowszy", Typ: "image/png", Bajty: 1})

	uzyj := func(co string, tablica uuid.UUID, konto int64, skrot, oryginal, chce string) {
		t.Helper()
		uzyty, err := m.UzyjPliku(t.Context(), tablica, konto, skrot, oryginal)
		if uzyty != chce || (chce == "") != errors.Is(err, ErrBrak) {
			t.Errorf("%s: skrót %q i błąd %v, a miał być skrót %q", co, uzyty, err, chce)
		}
	}
	uzyj("Kuba wiąże plik, do którego ma dostęp", tablicaKuby, kuba, "wspolny", "zdjecie", "wspolny")
	uzyj("Ola nie korzysta z powiązania Kuby", tablicaOli, ola, "inny", "zdjecie", "")
	uzyj("Kuba korzysta ze swojego", tablicaKuby, kuba, "inny", "zdjecie", "wspolny")
	uzyj("nieznany skrót nie zostaje powiązany", tablicaOli, ola, "inny", "zdjecie", "")

	uzyj("Ola wiąże swój plik", tablicaOli, ola, "wspolny", "zdjecie", "wspolny")
	uzyj("podany skrót jest ważniejszy i zastępuje powiązanie", tablicaOli, ola, "nowszy", "zdjecie", "nowszy")
	uzyj("Ola dostaje nowsze powiązanie", tablicaOli, ola, "inny", "zdjecie", "nowszy")
	uzyj("powiązanie Kuby zostało bez zmian", tablicaKuby, kuba, "inny", "zdjecie", "wspolny")

	uzyj("jeden plik ma jeden oryginał", tablicaOli, ola, "nowszy", "kopia", "nowszy")
	uzyj("poprzedni oryginał już nie działa", tablicaOli, ola, "inny", "zdjecie", "")
}

func TestPowiazanieZOryginalemNieDajeDostepu(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	_, tablicaOli := osobaZTablica(t, m)
	kuba, tablicaKuby := osobaZTablica(t, m)
	dolacz(t, m, tablicaOli, kuba)
	dodajPlik(t, m, tablicaOli, Plik{Skrot: "plik", Typ: "image/png", Bajty: 1})
	if _, err := m.UzyjPliku(t.Context(), tablicaOli, kuba, "plik", "zdjecie"); err != nil {
		t.Fatal(err)
	}
	if err := m.UsunCzlonka(t.Context(), tablicaOli, kuba); err != nil {
		t.Fatal(err)
	}
	if skrot, err := m.UzyjPliku(t.Context(), tablicaKuby, kuba, "inny", "zdjecie"); !errors.Is(err, ErrBrak) {
		t.Errorf("po utracie dostępu: skrót %q i błąd %v, a miał być ErrBrak", skrot, err)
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
