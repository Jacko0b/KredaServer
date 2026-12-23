// Testy komend właściciela: co przyjmują, a co odrzucają.

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestKomendy(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(t.TempDir(), "dane")
	const haslo = "Zielona-tablica-7319"
	for _, p := range []struct {
		argumenty []string
		wejscie   string
		blad      string
	}{
		{[]string{"konto", "Ola"}, haslo + "\r\nreszta", ""},
		{[]string{"konto", "ola"}, haslo, "nick jest zajęty"},
		{[]string{"konto", "Ola Nowak"}, haslo, "nick to od 1"},
		{[]string{"konto", "Kuba"}, "", "co najmniej 10"},
		{[]string{"haslo", "OLA"}, "Czerwona-kreda-4826", ""},
		{[]string{"haslo", "Kuba"}, haslo, "nie ma konta"},
		{[]string{"konto"}, haslo, "użycie"},
		{[]string{"inne", "Ola"}, haslo, "użycie"},
	} {
		_, err := komenda(t.Context(), folder, p.argumenty, strings.NewReader(p.wejscie))
		if (p.blad == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), p.blad) {
			t.Errorf("%q: błąd %v, a miał być %q", p.argumenty, err, p.blad)
		}
	}
}
