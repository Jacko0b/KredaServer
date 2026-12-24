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
		zapis, err := m.Zapisz(t.Context(), l)
		if err != nil {
			t.Fatal(err)
		}
		wersja = zapis.Wersja
	}
	return wersja
}

// dodajStareSlady wpisuje od razu do bazy ślady losowych elementów, wszystkie starsze niż czasSladow.
func dodajStareSlady(t *testing.T, m *Magazyn, tablica uuid.UUID, ile int) {
	t.Helper()
	_, err := m.zapis.ExecContext(t.Context(), `
		WITH RECURSIVE numery (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM numery WHERE i < ?)
		INSERT INTO kawalki (tablica, kawalek, element, wersja, odszedl)
		SELECT ?, (i % 64) || ',0', lower(hex(randomblob(16))), 0, 0 FROM numery`, ile, tablica)
	if err != nil {
		t.Fatal(err)
	}
}

func ileSladow(t *testing.T, m *Magazyn) (ile int) {
	t.Helper()
	err := m.odczyt.QueryRowContext(t.Context(), "SELECT count(*) FROM kawalki WHERE odszedl IS NOT NULL").Scan(&ile)
	if err != nil {
		t.Fatal(err)
	}
	return ile
}

func TestListaPonadLimitNieZapisujeNiczego(t *testing.T) {
	const pelna = maksWpisow / maksKawalkow
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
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
		o, err := m.CzytajKawalek(t.Context(), id, Kawalek{}, Postep{Od: wersja})
		if err != nil || o.Wersja != wersja || len(o.Elementy)+len(o.Usuniete) > 0 {
			t.Errorf("%s: po odrzuceniu różnice %+v i błąd %v, a miało ich nie być", nazwa, o, err)
		}
	}
}

func TestTransakcjaNieBierzeListPonadLimit(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	// Zapisujący bez własnej gorutyny, żeby było wiadomo, co czeka w kolejce.
	z := &zapisujacy{baza: m.zapis, kolejka: make(chan zlecenie, 3)}
	const polowa = maksWpisow / maksKawalkow / 2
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

func TestPelnaPorcjaStarychSladowZostawiaMiejsceNaJednaListe(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	dodajStareSlady(t, m, id, maksWpisow)
	z := &zapisujacy{baza: m.zapis, kolejka: make(chan zlecenie, 3)}
	for range cap(z.kolejka) {
		z.kolejka <- zlecenie{lista: listaZKreska(id)}
	}
	for _, chce := range []int{1, 2} {
		zlecenia, _, err := z.zapiszRazem(t.Context(), <-z.kolejka)
		if err != nil || len(zlecenia) != chce {
			t.Fatalf("w transakcji jest %d list (błąd %v), a miało być %d", len(zlecenia), err, chce)
		}
	}
}

func TestZalegloscSladowZnikaPorcjami(t *testing.T) {
	const pelna = maksWpisow / maksKawalkow
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	// Trzy listy usunięć odchodzą w tej samej sekundzie, a porcja miesza ich ślady. Ostatnia lista usuwa pół porcji.
	var usuniecia []Lista
	for _, ile := range []int{pelna, pelna, pelna / 2} {
		dodanie := dodanieDuzych(id, ile)
		zapiszListy(t, m, dodanie)
		usuniecie := Lista{ID: uuid.NewV4(), Tablica: id}
		for _, z := range dodanie.Zmiany {
			usuniecie.Zmiany = append(usuniecie.Zmiany, Zmiana{Operacja: Usun, Element: Element{ID: z.Element.ID}})
		}
		usuniecia = append(usuniecia, usuniecie)
	}
	przedUsunieciami := zapiszListy(t, m, listaZKreska(id))
	poUsunieciach := zapiszListy(t, m, usuniecia...)
	if _, err := m.zapis.ExecContext(t.Context(), "UPDATE kawalki SET odszedl = 0 WHERE odszedl IS NOT NULL"); err != nil {
		t.Fatal(err)
	}

	for _, zostaje := range []int{maksWpisow * 3 / 2, maksWpisow / 2, 0} {
		zapiszListy(t, m, listaZKreska(id))
		if ile := ileSladow(t, m); ile != zostaje {
			t.Fatalf("po zapisie jest %d śladów, a miało zostać %d", ile, zostaje)
		}
		for wersja := przedUsunieciami; wersja <= poUsunieciach; wersja++ {
			sprawdzCzytajacego(t, m, id, wersja, usuniecia[wersja-przedUsunieciami:])
		}
		o, err := m.CzytajKawalek(t.Context(), id, Kawalek{}, Postep{Od: przedUsunieciami})
		if err != nil || !o.OdNowa {
			t.Errorf("wersja sprzed skasowanych śladów: OdNowa %t i błąd %v, a miała być prośba o wczytanie od nowa", o.OdNowa, err)
		}
	}
}

// sprawdzCzytajacego sprawdza, że kto zna podaną wersję, wczyta kawałek od nowa albo dowie się o wszystkich
// późniejszych usunięciach.
func sprawdzCzytajacego(t *testing.T, m *Magazyn, tablica uuid.UUID, wersja int64, pozniejsze []Lista) {
	t.Helper()
	o, err := m.CzytajKawalek(t.Context(), tablica, Kawalek{}, Postep{Od: wersja})
	if err != nil {
		t.Fatal(err)
	}
	chce := 0
	for _, l := range pozniejsze {
		chce += len(l.Zmiany)
	}
	if !o.OdNowa && len(o.Usuniete) != chce {
		t.Errorf("różnice od wersji %d mają %d usuniętych elementów, a miały mieć %d", wersja, len(o.Usuniete), chce)
	}
}

// Architektura daje serwerowi 5 sekund na dopisanie tego, co czeka, a na tablicy jest do 10 osób.
func TestNajdrozszeListyZapisujaSieWCzasieZamykania(t *testing.T) {
	for nazwa, stareSlady := range map[string]int{"bez zaległości": 0, "z zaległością": 100_000} {
		t.Run(nazwa, func(t *testing.T) { sprawdzCzasZamykania(t, stareSlady) })
	}
}

func sprawdzCzasZamykania(t *testing.T, stareSlady int) {
	const osoby = 10
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	var przesuniecia []Lista
	for range osoby {
		dodanie := dodanieDuzych(id, maksWpisow/maksKawalkow/2)
		zapiszListy(t, m, dodanie)
		przesuniecie := Lista{ID: uuid.NewV4(), Tablica: id}
		for _, z := range dodanie.Zmiany {
			przesuniecie.Zmiany = append(przesuniecie.Zmiany, Zmiana{Operacja: Zmien, Element: duzyElement(z.Element.ID, 8)})
		}
		przesuniecia = append(przesuniecia, przesuniecie)
	}

	// Zaległość dochodzi po przygotowaniach, żeby nie skasowały jej wcześniejsze zapisy.
	dodajStareSlady(t, m, id, stareSlady)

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
