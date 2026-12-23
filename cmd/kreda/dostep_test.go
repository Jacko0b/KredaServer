// Przejście po całej tabeli adresów HTTP (serwer.Wzorce) jako niezalogowany i jako obca osoba.
// Nowy adres trafia tu sam. Konta zakłada ta sama komenda, której używa właściciel serwera.

package main

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/serwer"
)

const adresTestuDostepu = "http://kreda.test"

// Tylko te adresy architektura otwiera dla każdego. POST /api/konta pilnuje zaproszenie.
var otwarte = []string{"GET /", "GET /zdrowie", "POST /api/logowanie", "POST /api/konta"}

// Ten wzorzec łapie nieznane API, więc może odmawiać także kodem 404.
const nieznaneAPI = "GET /api/"

var parametr = regexp.MustCompile(`\{[^}]*\}`)

func zadanie(t *testing.T, h http.Handler, metoda, sciezka, tresc string, ciasteczko *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), metoda, sciezka, strings.NewReader(tresc))
	r.Header.Set("Origin", adresTestuDostepu)
	r.Header.Set("Content-Type", "application/json")
	if ciasteczko != nil {
		r.AddCookie(ciasteczko)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func zaloguj(t *testing.T, h http.Handler, nick, haslo string) *http.Cookie {
	t.Helper()
	w := zadanie(t, h, "POST", "/api/logowanie", `{"nick":"`+nick+`","haslo":"`+haslo+`"}`, nil)
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-kreda" {
			return c
		}
	}
	t.Fatalf("logowanie %s: status %d, brak ciasteczka", nick, w.Code)
	return nil
}

func TestDostepDoWszystkichAdresow(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "dane")
	const haslo = "Zielona-tablica-7319"
	for _, nick := range []string{"wlasciciel", "obcy"} {
		komenda := exec.CommandContext(t.Context(), "go", "run", ".", "konto", nick)
		komenda.Env = append(os.Environ(), "KREDA_DANE="+folder, "PORT=", "KREDA_STRONA=")
		komenda.Stdin = strings.NewReader(haslo + "\n")
		if wynik, err := komenda.CombinedOutput(); err != nil {
			t.Fatalf("kreda konto %s: %v\n%s", nick, err, wynik)
		}
	}
	dane, err := magazyn.Otworz(t.Context(), folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := dane.Zamknij(); err != nil {
			t.Error(err)
		}
	})
	strona := fstest.MapFS{"index.html": {Data: []byte("strona")}}
	h, err := serwer.Nowy(konta.Nowe(dane), strona, []string{adresTestuDostepu})
	if err != nil {
		t.Fatal(err)
	}

	wlasciciel := zaloguj(t, h, "wlasciciel", haslo)
	utworzona := zadanie(t, h, "POST", "/api/tablice", "", wlasciciel)
	id := strings.Trim(strings.TrimSpace(utworzona.Body.String()), `"`)
	if _, err := uuid.Parse(id); utworzona.Code != http.StatusOK || err != nil {
		t.Fatalf("nowa tablica: status %d, treść %q", utworzona.Code, utworzona.Body)
	}
	moja := zadanie(t, h, "GET", "/api/tablice/"+id, "", wlasciciel)
	for _, pole := range []string{`"nazwa":"Tablica bez nazwy"`, `"rola":"wlasciciel"`} {
		if !strings.Contains(moja.Body.String(), pole) {
			t.Errorf("moja tablica: brak %s w %q", pole, moja.Body)
		}
	}

	wzorce := serwer.Wzorce()
	for _, wymagany := range []string{
		"POST /api/logowanie", "DELETE /api/logowanie", "GET /api/tablice", "POST /api/tablice", "GET /api/tablice/{id}",
	} {
		if !slices.Contains(wzorce, wymagany) {
			t.Errorf("w tabeli brakuje %q", wymagany)
		}
	}

	for _, wzorzec := range wzorce {
		if slices.Contains(otwarte, wzorzec) {
			continue
		}
		metoda, sciezka, ok := strings.Cut(wzorzec, " ")
		if !ok {
			t.Errorf("%q: wzorzec bez metody", wzorzec)
			continue
		}
		adres := func(tablica string) string {
			return parametr.ReplaceAllString(strings.ReplaceAll(sciezka, "{id}", tablica), "x")
		}

		anonim := zadanie(t, h, metoda, adres(id), "", nil)
		if anonim.Code != http.StatusUnauthorized && !(wzorzec == nieznaneAPI && anonim.Code == http.StatusNotFound) {
			t.Errorf("%s bez sesji: status %d, a miał być 401", wzorzec, anonim.Code)
		}

		obcy := zaloguj(t, h, "obcy", haslo)
		cudza := zadanie(t, h, metoda, adres(id), "", obcy)
		if strings.Contains(cudza.Body.String(), id) {
			t.Errorf("%s: obca osoba widzi tablicę: %q", wzorzec, cudza.Body)
		}
		if !strings.Contains(sciezka, "{id}") {
			continue
		}
		nieistniejaca := zadanie(t, h, metoda, adres(uuid.NewV4().String()), "", obcy)
		if cudza.Code != http.StatusNotFound || cudza.Code != nieistniejaca.Code ||
			cudza.Body.String() != nieistniejaca.Body.String() || !sameNaglowki(cudza, nieistniejaca) {
			t.Errorf("%s: cudza %d %q, nieistniejąca %d %q, a obie miały być tym samym 404",
				wzorzec, cudza.Code, cudza.Body, nieistniejaca.Code, nieistniejaca.Body)
		}
	}
}

func sameNaglowki(a, b *httptest.ResponseRecorder) bool {
	return maps.EqualFunc(a.Result().Header, b.Result().Header, slices.Equal[[]string])
}
