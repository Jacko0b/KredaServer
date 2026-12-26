// Test zmiany nazwy tablicy przez API, gdy osoba traci prawo, zanim serwer odczyta całą treść żądania.

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
)

// trescPoZdarzeniu oddaje treść żądania dopiero po zdarzeniu, a serwer czyta ją już po sprawdzeniu prawa do adresu.
type trescPoZdarzeniu struct {
	zdarzenie func()
	tresc     *strings.Reader
}

func (t *trescPoZdarzeniu) Read(bufor []byte) (int, error) {
	if t.zdarzenie != nil {
		t.zdarzenie()
		t.zdarzenie = nil
	}
	return t.tresc.Read(bufor)
}

func TestNazwyNieZmieniaKtoStracilPrawoWTrakcieZadania(t *testing.T) {
	t.Parallel()
	dane, h := otworz(t, nowyFolder(t))
	const haslo = "Zielona-tablica-7319"
	for _, nick := range []string{"ola", "kuba"} {
		if err := konta.Nowe(dane).ZalozKonto(t.Context(), nick, haslo); err != nil {
			t.Fatal(err)
		}
	}
	ola, kuba := zaloguj(t, h, "ola", haslo), zaloguj(t, h, "kuba", haslo)
	adres := "/api/tablice/" + utworz(t, h, ola)
	wykonaj := func(metoda, sciezka, tresc string, kto *http.Cookie) string {
		t.Helper()
		w := zadanie(t, h, metoda, sciezka, tresc, kto)
		if w.Code != http.StatusOK && w.Code != http.StatusNoContent {
			t.Fatalf("%s %s: %d %q", metoda, sciezka, w.Code, w.Body)
		}
		return w.Body.String()
	}
	dolaczKube := func() {
		t.Helper()
		var zaproszenie struct{ Klucz string }
		if err := json.Unmarshal([]byte(wykonaj("POST", adres+"/zaproszenia", `{"osoby":1}`, ola)), &zaproszenie); err != nil {
			t.Fatal(err)
		}
		wykonaj("POST", "/api/dolaczenie", `{"klucz":"`+zaproszenie.Klucz+`"}`, kuba)
	}
	idKuby := func() string {
		t.Helper()
		var czlonkowie []struct{ ID json.Number }
		if err := json.Unmarshal([]byte(wykonaj("GET", adres+"/czlonkowie", "", ola)), &czlonkowie); err != nil {
			t.Fatal(err)
		}
		return czlonkowie[1].ID.String() // pierwszy jest właściciel
	}

	for _, p := range []struct {
		nazwa     string
		zdarzenie func()
		status    int
		tresc     string
	}{
		{"usunięcie z tablicy", func() { wykonaj("DELETE", adres+"/czlonkowie/"+idKuby(), "", ola) },
			http.StatusNotFound, "Nie ma takiej tablicy\n"},
		{"wylogowanie", func() { wykonaj("DELETE", "/api/logowanie", "", kuba) },
			http.StatusUnauthorized, "Zaloguj się\n"},
	} {
		dolaczKube()
		tresc := &trescPoZdarzeniu{p.zdarzenie, strings.NewReader(`{"nazwa":"Plan lekcji"}`)}
		if w := zadanieZTrescia(t, h, "PATCH", adres, tresc, kuba); w.Code != p.status || w.Body.String() != p.tresc {
			t.Errorf("%s: %d %q, a miało być %d %q", p.nazwa, w.Code, w.Body, p.status, p.tresc)
		}
		if tablica := wykonaj("GET", adres, "", ola); !strings.Contains(tablica, `"nazwa":"Tablica bez nazwy"`) {
			t.Errorf("%s: nazwa się zmieniła: %s", p.nazwa, tablica)
		}
	}
}
