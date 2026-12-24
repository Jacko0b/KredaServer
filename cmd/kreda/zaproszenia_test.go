// Testy zaproszeń przez API: założenie konta, pola do poprawienia i adresy tylko dla właściciela.

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/serwer"
)

func TestZaproszenieZakladaKontoZwyklegoCzlonka(t *testing.T) {
	t.Parallel()
	dane, h := otworz(t, nowyFolder(t))
	const haslo = "Czerwona-kreda-4826"
	if err := konta.Nowe(dane).ZalozKonto(t.Context(), "Ola", haslo); err != nil {
		t.Fatal(err)
	}
	ola := zaloguj(t, h, "ola", haslo)
	id := utworz(t, h, ola)
	var zaproszenie struct{ Klucz string }
	w := zadanie(t, h, "POST", "/api/tablice/"+id+"/zaproszenia", `{"osoby":1}`, ola)
	if err := json.Unmarshal(w.Body.Bytes(), &zaproszenie); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}

	zaloz := func(klucz, nick, haslo string) (int, string, []*http.Cookie) {
		w := zadanie(t, h, "POST", "/api/konta", fmt.Sprintf(`{"klucz":%q,"nick":%q,"haslo":%q}`, klucz, nick, haslo), nil)
		return w.Code, w.Body.String(), w.Result().Cookies()
	}
	for _, p := range []struct {
		klucz, nick, haslo string
		status             int
		tresc              string
	}{
		{"zmyslony", "ola", "krotkie", http.StatusNotFound, "To zaproszenie nie działa"},
		{zaproszenie.Klucz, "ola", haslo, http.StatusUnprocessableEntity, `"pole":"nick","powod":"Ten nick jest zajęty.`},
		{zaproszenie.Klucz, "zły nick", haslo, http.StatusUnprocessableEntity, `"pole":"nick"`},
		{zaproszenie.Klucz, "kuba", "krotkie", http.StatusUnprocessableEntity, `"pole":"haslo"`},
	} {
		if status, tresc, _ := zaloz(p.klucz, p.nick, p.haslo); status != p.status || !strings.Contains(tresc, p.tresc) {
			t.Errorf("%s, %s: %d %q, a miało być %d %q", p.nick, p.haslo, status, tresc, p.status, p.tresc)
		}
	}

	status, tresc, ciasteczka := zaloz(zaproszenie.Klucz, "kuba", haslo)
	if status != http.StatusOK || !strings.Contains(tresc, id) || len(ciasteczka) != 1 {
		t.Fatalf("nowe konto: %d %q, ciasteczek %d", status, tresc, len(ciasteczka))
	}
	kuba := ciasteczka[0]
	if w := zadanie(t, h, "GET", "/api/tablice/"+id, "", kuba); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"czlonek"`) {
		t.Errorf("tablica nowej osoby: %d %q", w.Code, w.Body)
	}

	sprawdzone := 0
	for _, wzorzec := range serwer.Wzorce() {
		if !strings.Contains(wzorzec, "/zaproszenia") && !strings.Contains(wzorzec, "/czlonkowie") {
			continue
		}
		sprawdzone++
		metoda, sciezka, _ := strings.Cut(wzorzec, " ")
		adres := parametr.ReplaceAllString(strings.Replace(sciezka, "{id}", id, 1), "1")
		if w := zadanie(t, h, metoda, adres, `{"osoby":1}`, kuba); w.Code != http.StatusForbidden {
			t.Errorf("%s jako członek: status %d, a miał być 403", wzorzec, w.Code)
		}
	}
	if sprawdzone != 5 {
		t.Errorf("adresów właściciela jest %d, a miało być 5", sprawdzone)
	}
}
