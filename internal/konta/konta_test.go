// Testy zasad: jakie hasła są dozwolone i że pusta przepustka nic nie daje.

package konta

import (
	"errors"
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

func TestPustaPrzepustkaJestOdrzucana(t *testing.T) {
	m, err := magazyn.Otworz(t.Context(), filepath.Join(t.TempDir(), "dane"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.Zamknij(); err != nil {
			t.Error(err)
		}
	})
	if _, _, err := Nowe(m).NazwaIRola(t.Context(), Przepustka{}); !errors.Is(err, ErrPustaPrzepustka) {
		t.Errorf("błąd %v, a miał być %v", err, ErrPustaPrzepustka)
	}
}
