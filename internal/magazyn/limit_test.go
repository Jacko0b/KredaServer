// Testy limitu pracy: jedna osoba nie może na długo zająć zapisującego, który jest wspólny dla wszystkich tablic.

package magazyn

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"
)

const najwiecejKawalkow = 64 // tyle wpisów może mieć jeden element

// duzyElement zajmuje 8×8 kawałków, zaczynając od podanej kolumny.
func duzyElement(id uuid.UUID, kolumna int64) Element {
	obrys := Obrys{X0: kolumna * bokKawalka, X1: (kolumna+8)*bokKawalka - 1, Y1: 8*bokKawalka - 1}
	return Element{ID: id, Rodzaj: "kreska", Obrys: obrys, Wyglad: json.RawMessage(`{}`)}
}

func dodanieDuzych(tablica uuid.UUID, ile int) Lista {
	l := Lista{ID: uuid.NewV4(), Tablica: tablica}
	for range ile {
		l.Zmiany = append(l.Zmiany, Zmiana{Operacja: Dodaj, Element: duzyElement(uuid.NewV4(), 0)})
	}
	return l
}

func zapiszListy(t *testing.T, m *Magazyn, listy ...Lista) (wersja int64) {
	t.Helper()
	for _, l := range listy {
		var err error
		if wersja, err = m.Zapisz(t.Context(), l); err != nil {
			t.Fatal(err)
		}
	}
	return wersja
}

func TestListaPonadLimitNieZapisujeNiczego(t *testing.T) {
	const pelna = maksWpisow / najwiecejKawalkow
	m := otworz(t, nowyFolder(t))
	id := dodaj(t, m)
	pierwsza, druga := dodanieDuzych(id, pelna), dodanieDuzych(id, 1)
	wersja := zapiszListy(t, m, pierwsza, druga)

	var usuniecia, przesuniecia, powtorki []Zmiana
	for _, z := range append(pierwsza.Zmiany, druga.Zmiany...) {
		usuniecia = append(usuniecia, Zmiana{Operacja: Usun, Element: Element{ID: z.Element.ID}})
	}
	for i := range pelna/2 + 1 {
		przesuniecia = append(przesuniecia, Zmiana{Operacja: Zmien, Element: duzyElement(pierwsza.Zmiany[i].Element.ID, 8)})
		powtorki = append(powtorki, Zmiana{Operacja: Zmien, Element: duzyElement(druga.Zmiany[0].Element.ID, int64(8*i))})
	}
	for nazwa, zmiany := range map[string][]Zmiana{
		"dodania":                      dodanieDuzych(id, pelna+1).Zmiany,
		"usunięcia":                    usuniecia,
		"przesunięcia":                 przesuniecia,
		"powtórzenia jednego elementu": powtorki,
	} {
		_, err := m.Zapisz(t.Context(), Lista{ID: uuid.NewV4(), Tablica: id, Zmiany: zmiany})
		if !errors.Is(err, ErrZaDuzaLista) {
			t.Errorf("%s: błąd %v, a miał być ErrZaDuzaLista", nazwa, err)
		}
		o, err := m.CzytajKawalek(t.Context(), id, Kawalek{}, wersja)
		if err != nil || o.Wersja != wersja || len(o.Elementy)+len(o.Usuniete) > 0 {
			t.Errorf("%s: po odrzuceniu różnice %+v i błąd %v, a miało ich nie być", nazwa, o, err)
		}
	}
}

func TestTransakcjaNieBierzeListPonadLimit(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := dodaj(t, m)
	// Zapisujący bez własnej gorutyny, żeby było wiadomo, co czeka w kolejce.
	z := &zapisujacy{baza: m.zapis, kolejka: make(chan zlecenie, 3)}
	const polowa = maksWpisow / najwiecejKawalkow / 2
	for range cap(z.kolejka) {
		z.kolejka <- zlecenie{lista: dodanieDuzych(id, polowa)}
	}
	for _, chce := range []int{2, 1} {
		zlecenia, wyniki, err := z.zapiszRazem(t.Context(), <-z.kolejka)
		if err != nil || len(zlecenia) != chce || len(wyniki) != chce {
			t.Fatalf("w transakcji jest %d list i %d wyników (błąd %v), a miało być %d", len(zlecenia), len(wyniki), err, chce)
		}
	}
}

// Architektura daje serwerowi 5 sekund na dopisanie tego, co czeka, a na tablicy jest do 10 osób.
func TestNajdrozszeListyZapisujaSieWCzasieZamykania(t *testing.T) {
	const osoby = 10
	m := otworz(t, nowyFolder(t))
	id := dodaj(t, m)
	var przesuniecia []Lista
	for range osoby {
		dodanie := dodanieDuzych(id, maksWpisow/najwiecejKawalkow/2)
		zapiszListy(t, m, dodanie)
		przesuniecie := Lista{ID: uuid.NewV4(), Tablica: id}
		for _, z := range dodanie.Zmiany {
			przesuniecie.Zmiany = append(przesuniecie.Zmiany, Zmiana{Operacja: Zmien, Element: duzyElement(z.Element.ID, 8)})
		}
		przesuniecia = append(przesuniecia, przesuniecie)
	}

	start := time.Now()
	var grupa sync.WaitGroup
	for _, l := range przesuniecia {
		grupa.Go(func() {
			if _, err := m.Zapisz(t.Context(), l); err != nil {
				t.Error(err)
			}
		})
	}
	grupa.Wait()
	if err := m.Zamknij(); err != nil {
		t.Fatal(err)
	}
	czas := time.Since(start)
	t.Logf("%d najdroższych list i zamknięcie: %v", osoby, czas)
	if czas > 5*time.Second {
		t.Errorf("trwało %v, a może najwyżej 5 s", czas)
	}
}
