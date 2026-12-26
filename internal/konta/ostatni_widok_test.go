// Testy ostatniego widoku: czyj jest, która karta wygrywa i kiedy trafia do bazy.

package konta

import (
	"testing"
	"testing/synctest"
	"time"
)

// srodekWidoku zwraca x zapamiętanego widoku, a 0, gdy żadnego nie ma.
func srodekWidoku(t *testing.T, k *Konta, p Przepustka) int64 {
	t.Helper()
	widok, err := k.OstatniWidok(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	if widok == nil {
		return 0
	}
	return widok.X
}

func TestOstatniWidokZostajePoWyjsciuTylkoDlaTejOsoby(t *testing.T) {
	k := noweKonta(t)
	wlasciciel, czlonek := tablicaZCzlonkiem(t, k)
	_, karta := dopokiMaPrawo(t, k, wlasciciel)

	karta.Patrzy(100, 200, 1.5, time.Now())
	if x := srodekWidoku(t, k, wlasciciel); x != 100 {
		t.Errorf("przy otwartej karcie widok ma x=%d", x)
	}
	karta.Wyszla()

	if x := srodekWidoku(t, k, wlasciciel); x != 100 {
		t.Errorf("po wyjściu widok ma x=%d", x)
	}
	if x := srodekWidoku(t, k, czlonek); x != 0 {
		t.Errorf("druga osoba dostała cudzy widok, x=%d", x)
	}
}

func TestWygrywaWidokZKartyZNowszymDzialaniem(t *testing.T) {
	k := noweKonta(t)
	wlasciciel, _ := tablicaZCzlonkiem(t, k)
	_, czynna := dopokiMaPrawo(t, k, wlasciciel)
	_, zapomniana := dopokiMaPrawo(t, k, wlasciciel)
	teraz := time.Now()

	czynna.Patrzy(100, 0, 1, teraz)
	zapomniana.Patrzy(200, 0, 1, teraz.Add(-time.Hour))
	if x := srodekWidoku(t, k, wlasciciel); x != 100 {
		t.Errorf("przy otwartych kartach x=%d", x)
	}
	czynna.Wyszla()
	zapomniana.Wyszla()
	if x := srodekWidoku(t, k, wlasciciel); x != 100 {
		t.Errorf("po wyjściu zapomnianej ostatniej x=%d", x)
	}
}

func TestOtwartaKartaZapisujeWidokCoPewienCzas(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := noweKonta(t)
		wlasciciel, _ := tablicaZCzlonkiem(t, k)
		_, karta := dopokiMaPrawo(t, k, wlasciciel)
		zapisany := func() int64 {
			t.Helper()
			widok, err := k.magazyn.OstatniWidok(t.Context(), wlasciciel.tablica, wlasciciel.osoba.id)
			if err != nil {
				return 0
			}
			return widok.X
		}

		// Bez działania osoby, jak w karcie, która tylko podąża.
		dzialanie := time.Now()
		for _, x := range []int64{100, 200} {
			karta.Patrzy(x, 0, 1, dzialanie)
			dzialanie = dzialanie.Add(-time.Second) // opóźnienie łącza nie może cofnąć karty
			if teraz := zapisany(); teraz == x {
				t.Errorf("widok x=%d trafił do bazy od razu", x)
			}
			time.Sleep(coIleSprawdzac + time.Second)
			if teraz := zapisany(); teraz != x {
				t.Errorf("po chwili w bazie jest x=%d, a nie %d", teraz, x)
			}
		}
	})
}
