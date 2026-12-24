// Testy zaproszeń: kto zajmuje miejsce, kto nie, i co zostaje w bazie po odmowie.

package magazyn

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
	"uuid"
)

var (
	dzis  = time.Unix(1_000_000, 0)
	jutro = dzis.Add(24 * time.Hour)
)

func dodajZaproszenie(t *testing.T, m *Magazyn, tablica uuid.UUID, klucz string, miejsca int) int64 {
	t.Helper()
	id, err := m.DodajZaproszenie(t.Context(), tablica, []byte(klucz), miejsca, dzis, jutro)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func sprawdzWolne(t *testing.T, m *Magazyn, tablica uuid.UUID, chce ...int) {
	t.Helper()
	zaproszenia, err := m.CzynneZaproszenia(t.Context(), tablica, dzis)
	if err != nil {
		t.Fatal(err)
	}
	var wolne []int
	for _, z := range zaproszenia {
		wolne = append(wolne, z.Wolne)
	}
	if fmt.Sprint(wolne) != fmt.Sprint(chce) {
		t.Errorf("wolne miejsca w czynnych zaproszeniach: %v, a miały być %v", wolne, chce)
	}
}

func TestJednoMiejsceZajmujeJednaOsoba(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	tablica := DodajTablice(t, m)
	dodajZaproszenie(t, m, tablica, "klucz", 1)
	const chetni = 20
	wyniki := make([]error, chetni)
	var razem sync.WaitGroup
	for i := range chetni {
		konto := dodajKonto(t, m)
		razem.Go(func() { _, wyniki[i] = m.Dolacz(t.Context(), []byte("klucz"), konto.ID, dzis) })
	}
	razem.Wait()

	weszlo := 0
	for _, err := range wyniki {
		if err == nil {
			weszlo++
		} else if !errors.Is(err, ErrBrak) {
			t.Error(err)
		}
	}
	czlonkowie, err := m.CzlonkowieTablicy(t.Context(), tablica)
	if err != nil || weszlo != 1 || len(czlonkowie) != 2 {
		t.Errorf("weszło %d osób, a członków jest %d (%v)", weszlo, len(czlonkowie), err)
	}
}

func TestCzlonekNieZajmujeMiejsca(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	tablica, konto := DodajTablice(t, m), dodajKonto(t, m)
	dodajZaproszenie(t, m, tablica, "klucz", 2)
	for range 2 {
		if jest, err := m.Dolacz(t.Context(), []byte("klucz"), konto.ID, dzis); err != nil || jest != tablica {
			t.Fatalf("tablica %s, %v", jest, err)
		}
	}
	sprawdzWolne(t, m, tablica, 1)
}

func TestZajetyNickNieZajmujeMiejsca(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	tablica, zajety := DodajTablice(t, m), dodajKonto(t, m).Nick
	dodajZaproszenie(t, m, tablica, "klucz", 1)

	zaloz := func(klucz, nick string) error {
		_, _, err := m.DodajKontoZZaproszenia(t.Context(), []byte(klucz), nick, nick, []byte("skrót"), dzis)
		return err
	}
	if err := zaloz("klucz", zajety); !errors.Is(err, ErrNickZajety) {
		t.Errorf("zajęty nick: %v", err)
	}
	sprawdzWolne(t, m, tablica, 1)
	if err := zaloz("zmyślony", zajety); !errors.Is(err, ErrBrak) {
		t.Errorf("zajęty nick bez zaproszenia: %v", err)
	}
	if err := zaloz("zmyślony", "nowy"); !errors.Is(err, ErrBrak) {
		t.Errorf("nowy nick bez zaproszenia: %v", err)
	}
	if _, err := m.ZnajdzKonto(t.Context(), "nowy"); !errors.Is(err, ErrBrak) {
		t.Errorf("konto po odmowie: %v", err)
	}
	if err := zaloz("klucz", "nowy"); err != nil {
		t.Error(err)
	}
	sprawdzWolne(t, m, tablica)
}

func TestNieczynneZaproszenieNikogoNieWpuszcza(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	tablica, inna, konto := DodajTablice(t, m), DodajTablice(t, m), dodajKonto(t, m)
	cofniete := dodajZaproszenie(t, m, tablica, "cofnięte", 1)
	dodajZaproszenie(t, m, tablica, "wygasłe", 1)

	if err := m.UsunZaproszenie(t.Context(), inna, cofniete); err != nil {
		t.Fatal(err)
	}
	sprawdzWolne(t, m, tablica, 1, 1) // z innej tablicy nie da się cofnąć
	if err := m.UsunZaproszenie(t.Context(), tablica, cofniete); err != nil {
		t.Fatal(err)
	}
	for klucz, kiedy := range map[string]time.Time{"cofnięte": dzis, "wygasłe": jutro, "zmyślone": dzis} {
		if _, err := m.Dolacz(t.Context(), []byte(klucz), konto.ID, kiedy); !errors.Is(err, ErrBrak) {
			t.Errorf("%s: dołączenie %v", klucz, err)
		}
		if err := m.SprawdzZaproszenie(t.Context(), []byte(klucz), kiedy); !errors.Is(err, ErrBrak) {
			t.Errorf("%s: sprawdzenie %v", klucz, err)
		}
	}
}

func TestNoweZaproszenieKasujePorcjeWygaslych(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	tablica := DodajTablice(t, m)
	for i := range porcjaWygaslych + 5 {
		dodajZaproszenie(t, m, tablica, fmt.Sprint(i), 1)
	}
	for _, chce := range []int{6, 2} { // reszta zaległości i nowe zaproszenie, a potem oba nowe
		if _, err := m.DodajZaproszenie(t.Context(), tablica, fmt.Append(nil, "nowe", chce), 1, jutro, jutro.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		var ile int
		if err := m.odczyt.QueryRowContext(t.Context(), "SELECT count(*) FROM zaproszenia").Scan(&ile); err != nil || ile != chce {
			t.Errorf("zostało %d zaproszeń (%v), a miało %d", ile, err, chce)
		}
	}
}

func TestWlascicielaNieDaSieUsunac(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	tablica, wlasciciel := uuid.NewV4(), dodajKonto(t, m)
	if err := m.DodajTablice(t.Context(), tablica, wlasciciel.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.UsunCzlonka(t.Context(), tablica, wlasciciel.ID); err != nil {
		t.Fatal(err)
	}
	if rola, err := m.RolaNaTablicy(t.Context(), tablica, wlasciciel.ID); err != nil || rola != Wlasciciel {
		t.Errorf("rola %q, %v", rola, err)
	}
}
