// Testy przydzielania kolorów osobom na tablicy.

package pokoj

import "testing"

func TestKolorOsobyJestWspolnyDlaJejKartIZwalniaSieZOstatnia(t *testing.T) {
	p := &pokoj{}
	wejdz := func(konto int64) *karta {
		k := &karta{osoba: &osoba{konto: konto}}
		k.kolor = p.kolorDla(k.osoba)
		p.karty = append(p.karty, k)
		return k
	}
	sprawdzKolor := func(k *karta, chce int) {
		t.Helper()
		if k.kolor != chce {
			t.Errorf("konto %d ma kolor %d, a miało mieć %d", k.osoba.konto, k.kolor, chce)
		}
	}

	sprawdzKolor(wejdz(1), 0)
	sprawdzKolor(wejdz(2), 1)
	sprawdzKolor(wejdz(1), 0)
	sprawdzKolor(wejdz(3), 2)

	p.karty = p.karty[1:] // konto 1 ma jeszcze drugą kartę
	sprawdzKolor(wejdz(4), 3)

	p.karty = p.karty[2:] // zostały konta 3 i 4
	sprawdzKolor(wejdz(5), 0)
	sprawdzKolor(wejdz(6), 1)
}
