// Przejście po całej tabeli adresów HTTP (serwer.Wzorce) jako niezalogowany i jako obca osoba.
// Nowy adres trafia tu sam. Konta zakłada ta sama komenda, której używa właściciel serwera.

package main

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/serwer"
)

// Tylko te adresy architektura otwiera dla każdego. POST /api/konta pilnuje zaproszenie.
var otwarte = []string{"GET /", "GET /zdrowie", "POST /api/logowanie", "POST /api/konta"}

// Ten wzorzec łapie nieznane API, więc może odmawiać także kodem 404.
const nieznaneAPI = "GET /api/"

// Ten adres kończy sesję obcej osoby, więc tylko po nim trzeba ją zalogować ponownie. Każde logowanie liczy skrót hasła,
// a to z wykrywaniem wyścigów trwa kilka sekund.
const wylogowanie = "DELETE /api/logowanie"

var parametr = regexp.MustCompile(`\{[^}]*\}`)

func TestDostepDoWszystkichAdresow(t *testing.T) {
	t.Parallel()
	folder := nowyFolder(t)
	_, h := otworz(t, folder)
	const haslo = "Zielona-tablica-7319"
	for _, nick := range []string{"wlasciciel", "obcy"} {
		if _, err := komenda(t.Context(), folder, []string{"konto", nick}, strings.NewReader(haslo+"\n")); err != nil {
			t.Fatalf("kreda konto %s: %v", nick, err)
		}
	}

	wlasciciel := zaloguj(t, h, "wlasciciel", haslo)
	utworzona := zadanie(t, h, "POST", "/api/tablice", "", wlasciciel)
	id := strings.Trim(strings.TrimSpace(utworzona.Body.String()), `"`)
	if _, err := uuid.Parse(id); utworzona.Code != http.StatusOK || err != nil {
		t.Fatalf("nowa tablica: status %d, treść %q", utworzona.Code, utworzona.Body)
	}
	moja := zadanie(t, h, "GET", "/api/tablice/"+id, "", wlasciciel)
	for _, pole := range []string{`"nazwa":"Tablica bez nazwy"`, `"rola":"wlasciciel"`, `"nick":"wlasciciel"`} {
		if !strings.Contains(moja.Body.String(), pole) {
			t.Errorf("moja tablica: brak %s w %q", pole, moja.Body)
		}
	}

	wzorce := serwer.Wzorce()
	for _, wymagany := range []string{
		"POST /api/logowanie", wylogowanie, "GET /api/tablice", "POST /api/tablice", "GET /api/tablice/{id}",
		"PATCH /api/tablice/{id}",
		"GET /api/tablice/{id}/ws",
		"POST /api/tablice/{id}/obrazy/{skrot}", "GET /api/tablice/{id}/obrazy/{skrot}", "PUT /api/tablice/{id}/obrazy/{skrot}",
		"POST /api/konta", "POST /api/dolaczenie",
		"GET /api/tablice/{id}/zaproszenia", "POST /api/tablice/{id}/zaproszenia",
		"DELETE /api/tablice/{id}/zaproszenia/{zaproszenie}",
		"GET /api/tablice/{id}/czlonkowie", "DELETE /api/tablice/{id}/czlonkowie/{konto}",
	} {
		if !slices.Contains(wzorce, wymagany) {
			t.Errorf("w tabeli brakuje %q", wymagany)
		}
	}

	obcy := zaloguj(t, h, "obcy", haslo)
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
		if anonim.Code != http.StatusUnauthorized && (wzorzec != nieznaneAPI || anonim.Code != http.StatusNotFound) {
			t.Errorf("%s bez sesji: status %d, a miał być 401", wzorzec, anonim.Code)
		}

		cudza := zadanie(t, h, metoda, adres(id), "", obcy)
		if strings.Contains(cudza.Body.String(), id) {
			t.Errorf("%s: obca osoba widzi tablicę: %q", wzorzec, cudza.Body)
		}
		if wzorzec == wylogowanie {
			obcy = zaloguj(t, h, "obcy", haslo)
		}
		if !strings.Contains(sciezka, "{id}") {
			continue
		}
		nieistniejaca := zadanie(t, h, metoda, adres(uuid.NewV4().String()), "", obcy)
		if cudza.Code != http.StatusNotFound || cudza.Code != nieistniejaca.Code ||
			cudza.Body.String() != nieistniejaca.Body.String() || !takieSameNaglowki(cudza, nieistniejaca) {
			t.Errorf("%s: cudza %d %q, nieistniejąca %d %q, a obie miały być tym samym 404",
				wzorzec, cudza.Code, cudza.Body, nieistniejaca.Code, nieistniejaca.Body)
		}
	}
}

func takieSameNaglowki(a, b *httptest.ResponseRecorder) bool {
	return maps.EqualFunc(a.Result().Header, b.Result().Header, slices.Equal[[]string])
}
