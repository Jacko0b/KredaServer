// Testy reguł nazwy tablicy.

package konta

import (
	"errors"
	"strings"
	"testing"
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
