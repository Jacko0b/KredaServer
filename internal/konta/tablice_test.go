// Testy nazwy tablicy: reguły i prawo do zmiany.

package konta

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSprawdzNazwe(t *testing.T) {
	const pusta, niedozwolone = "Wpisz nazwę tablicy.", "Nazwa zawiera niedozwolone znaki."
	for nazwa, powod := range map[string]string{
		"a":                           "",
		strings.Repeat("ż", 59) + "🎨": "",
		"👩‍🏫":                         "", // złożone emoji ma w środku niewidoczny łącznik
		"":                            pusta,
		"\u200b \u200b":               pusta,
		"\u3164":                      pusta,
		strings.Repeat("a", 61):       "Nazwa może mieć najwyżej 60 znaków. Ta ma 61.",
		"dwie\nlinie":                 niedozwolone,
		"zero\x00":                    niedozwolone,
	} {
		err := sprawdzNazwe(nazwa)
		if powod == "" && err != nil || powod != "" && !errors.Is(err, BladPola{"nazwa", powod}) {
			t.Errorf("sprawdzNazwe(%q) = %v, a miało być %q", nazwa, err, powod)
		}
	}
}

func TestZmianaNazwySprawdzaPrawoWChwiliZapisu(t *testing.T) {
	for nazwa, p := range map[string]struct {
		zabierz func(k *Konta, wlasciciel, czlonek Przepustka) error
		chce    error
	}{
		"nic się nie zmieniło": {func(*Konta, Przepustka, Przepustka) error { return nil }, nil},
		"usunięcie z tablicy": {func(k *Konta, wlasciciel, czlonek Przepustka) error {
			return k.UsunCzlonka(t.Context(), wlasciciel, czlonek.osoba.id)
		}, ErrBrakTablicy},
		"wylogowanie": {func(k *Konta, _, czlonek Przepustka) error {
			return k.Wyloguj(t.Context(), czlonek.osoba)
		}, ErrBrakSesji},
		"zmiana hasła": {func(k *Konta, _, czlonek Przepustka) error {
			return k.magazyn.ZmienHaslo(t.Context(), czlonek.Nick(), []byte("nowy skrót"))
		}, ErrBrakSesji},
		"wygaśnięcie sesji": {func(k *Konta, _, czlonek Przepustka) error {
			return k.magazyn.OdnotujUzycie(t.Context(), czlonek.osoba.sesja, time.Now().Add(-waznoscSesji))
		}, ErrBrakSesji},
	} {
		t.Run(nazwa, func(t *testing.T) {
			k := noweKonta(t)
			wlasciciel, czlonek := tablicaZCzlonkiem(t, k)
			przed, _, err := k.NazwaIRola(t.Context(), wlasciciel)
			if err != nil {
				t.Fatal(err)
			}
			if err := p.zabierz(k, wlasciciel, czlonek); err != nil {
				t.Fatal(err)
			}

			if _, err := k.ZmienNazwe(t.Context(), czlonek, "Plan lekcji"); !errors.Is(err, p.chce) {
				t.Errorf("błąd %v, a miał być %v", err, p.chce)
			}
			po, _, err := k.NazwaIRola(t.Context(), wlasciciel)
			if zmieniona := po != przed; err != nil || zmieniona != (p.chce == nil) {
				t.Errorf("nazwa przed %q, po %q, błąd %v", przed, po, err)
			}
		})
	}
}
