// Testy zasad: jakie hasła są dozwolone, jak liczą się niedozwolone nicki i że pusta przepustka nic nie daje.

package konta

import (
	"errors"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

func TestNoweHaslo(t *testing.T) {
	for haslo, chce := range map[string]error{
		"krotkie-9":               errKrotkieHaslo,
		"żółć żółć":               errKrotkieHaslo, // 9 znaków, choć 17 bajtów
		"żółć żółć!":              nil,
		strings.Repeat("x", 72):   nil,
		strings.Repeat("ż", 37):   errDlugieHaslo,
		"1234567890":              errPopularneHaslo,
		"Password123":             errPopularneHaslo,
		"Zielona-tablica-7319":    nil,
		"1234567890\nqwertyuiop1": nil, // lista to całe hasła, a nie fragment pliku
	} {
		if err := sprawdzNoweHaslo(haslo); !errors.Is(err, chce) {
			t.Errorf("%q: %v, a miało być %v", haslo, err, chce)
		}
	}
}

func TestZaDlugieHasloNiePasuje(t *testing.T) {
	h := noweHasla()
	haslo := strings.Repeat("x", najwiecejBajtow)
	skrot, err := h.nowySkrot(t.Context(), haslo)
	if err != nil {
		t.Fatal(err)
	}
	for proba, chce := range map[string]bool{haslo: true, haslo + "y": false} {
		if jest, err := h.pasuje(t.Context(), skrot, proba); err != nil || jest != chce {
			t.Errorf("%d bajtów: %t (%v), a miało być %t", len(proba), jest, err, chce)
		}
	}
}

func noweKonta(t *testing.T) *Konta {
	t.Helper()
	m, err := magazyn.Otworz(t.Context(), filepath.Join(t.TempDir(), "dane"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.Zamknij(); err != nil {
			t.Error(err)
		}
	})
	return Nowe(m)
}

func TestNiedozwoloneNickiLiczaSieRazem(t *testing.T) {
	k := noweKonta(t)
	adres := netip.MustParseAddr("192.0.2.1")
	for _, nick := range []string{"zły nick", strings.Repeat("x", 3900)} {
		if _, err := k.Zaloguj(t.Context(), nick, "zle-haslo-1", adres); !errors.Is(err, ErrZleDane) {
			t.Errorf("błąd %v, a miał być %v", err, ErrZleDane)
		}
	}
	if wspolne, _ := k.hamulec.liczniki("", siecAdresu(adres)); wspolne.nieudane != 2 {
		t.Errorf("wspólny licznik ma %d prób, a miał mieć 2", wspolne.nieudane)
	}
}

func TestPustaPrzepustkaJestOdrzucana(t *testing.T) {
	if _, _, err := noweKonta(t).NazwaIRola(t.Context(), Przepustka{}); !errors.Is(err, ErrPustaPrzepustka) {
		t.Errorf("błąd %v, a miał być %v", err, ErrPustaPrzepustka)
	}
}
