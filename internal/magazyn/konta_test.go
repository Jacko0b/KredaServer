// Testy sesji: ważność, zmiana hasła i logowanie, które ją wyprzedziło.

package magazyn

import (
	"errors"
	"testing"
	"time"
)

func TestSesjaWygasaBezUzycia(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	konto := dodajKonto(t, m)
	skrot, start := []byte("klucz"), time.Unix(1_000_000, 0)
	if err := m.DodajSesje(t.Context(), skrot, konto, start); err != nil {
		t.Fatal(err)
	}

	if s, err := m.ZnajdzSesje(t.Context(), skrot, start.Add(-time.Second)); err != nil || s.Konto != konto.ID || !s.Uzyto.Equal(start) {
		t.Errorf("ważna sesja: %+v, %v", s, err)
	}
	if _, err := m.ZnajdzSesje(t.Context(), skrot, start); !errors.Is(err, ErrBrak) {
		t.Errorf("wygasła sesja: %v", err)
	}
	if err := m.OdnotujUzycie(t.Context(), skrot, start.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := m.UsunStareSesje(t.Context(), start); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ZnajdzSesje(t.Context(), skrot, start); err != nil {
		t.Errorf("sesja przedłużona użyciem: %v", err)
	}
}

func TestZmianaHaslaKonczySesje(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	stare, inna := dodajKonto(t, m), dodajKonto(t, m)
	teraz := time.Now()
	for skrot, konto := range map[string]Konto{"pierwsza": stare, "druga": stare, "inna": inna} {
		if err := m.DodajSesje(t.Context(), []byte(skrot), konto, teraz); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.ZmienHaslo(t.Context(), stare.Nick, []byte("nowy skrót")); err != nil {
		t.Fatal(err)
	}

	for skrot, chce := range map[string]error{"pierwsza": ErrBrak, "druga": ErrBrak, "inna": nil} {
		if _, err := m.ZnajdzSesje(t.Context(), []byte(skrot), time.Time{}); !errors.Is(err, chce) {
			t.Errorf("sesja %s: %v, a miało być %v", skrot, err, chce)
		}
	}
	if err := m.DodajSesje(t.Context(), []byte("spóźniona"), stare, teraz); !errors.Is(err, ErrBrak) {
		t.Errorf("sesja po sprawdzeniu starego hasła: %v", err)
	}
}
