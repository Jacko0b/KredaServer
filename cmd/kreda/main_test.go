// Testy API na złożonych serwisach i prawdziwej bazie w folderze tymczasowym.

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/obrazy"
	"github.com/KredaWhiteboard/KredaServer/internal/pokoj"
	"github.com/KredaWhiteboard/KredaServer/internal/serwer"
)

const wlasnyAdres = "http://kreda.test"

// nowyFolder podaje ścieżkę, pod którą nic jeszcze nie ma, więc folder zakłada magazyn.
func nowyFolder(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "dane")
}

func otworz(t *testing.T, folder string) (*magazyn.Magazyn, http.Handler) {
	t.Helper()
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
	pliki, err := obrazy.Nowe(dane, filepath.Join(folder, "obrazy"))
	if err != nil {
		t.Fatal(err)
	}
	h, err := serwer.Nowy(konta.Nowe(dane), pokoj.Nowe(dane), pliki, strona, []string{wlasnyAdres})
	if err != nil {
		t.Fatal(err)
	}
	return dane, h
}

func zadanie(t *testing.T, h http.Handler, metoda, sciezka, tresc string, ciasteczko *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	return zadanieZTrescia(t, h, metoda, sciezka, strings.NewReader(tresc), ciasteczko)
}

func zadanieZTrescia(t *testing.T, h http.Handler, metoda, sciezka string, tresc io.Reader, ciasteczko *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), metoda, sciezka, tresc)
	r.Header.Set("Origin", wlasnyAdres)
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

func utworz(t *testing.T, h http.Handler, ciasteczko *http.Cookie) string {
	t.Helper()
	w := zadanie(t, h, "POST", "/api/tablice", "", ciasteczko)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var id string
	if err := json.Unmarshal(w.Body.Bytes(), &id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTablice(t *testing.T) {
	t.Parallel()
	dane, h := otworz(t, nowyFolder(t))
	const haslo = "Czerwona-kreda-4826"
	if err := konta.Nowe(dane).ZalozKonto(t.Context(), "ola", haslo); err != nil {
		t.Fatal(err)
	}
	ola := zaloguj(t, h, "ola", haslo)
	id := utworz(t, h, ola)

	for sciezka, chce := range map[string]int{
		id:                                  http.StatusOK,
		strings.ToUpper(id):                 http.StatusOK,
		uuid.NewV4().String():               http.StatusNotFound,
		"abc":                               http.StatusBadRequest,
		id + "0":                            http.StatusBadRequest,
		strings.ReplaceAll(id, "-", ""):     http.StatusBadRequest,
		"{" + id + "}":                      http.StatusBadRequest,
		"urn:uuid:" + id:                    http.StatusBadRequest,
		strings.Replace(id, id[:1], "g", 1): http.StatusBadRequest,
	} {
		if w := zadanie(t, h, "GET", "/api/tablice/"+sciezka, "", ola); w.Code != chce {
			t.Errorf("%s: status %d, a miał być %d", sciezka, w.Code, chce)
		}
	}
}

func TestObcaStronaNieTworzyTablicy(t *testing.T) {
	_, h := otworz(t, nowyFolder(t))
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/api/tablice", nil)
	r.Header.Set("Origin", "http://obcy.test")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("status %d, a miał być 403", w.Code)
	}
}

func TestStronaNieZaslaniaAPI(t *testing.T) {
	_, h := otworz(t, nowyFolder(t))
	if w := zadanie(t, h, "GET", "/tablica/abc", "", nil); w.Code != http.StatusOK || w.Body.String() != "strona" {
		t.Errorf("trasa strony: status %d, treść %q", w.Code, w.Body)
	}
	if w := zadanie(t, h, "GET", "/api/nie-ma", "", nil); w.Code != http.StatusNotFound {
		t.Errorf("nieznane API: status %d", w.Code)
	}
}

func TestWlasneAdresy(t *testing.T) {
	for lista, chce := range map[string][]string{
		"":                                    {"http://localhost:8080"},
		"https://kreda.test":                  {"https://kreda.test"},
		" https://a.test/ ,,http://b.test:81": {"https://a.test", "http://b.test:81"},
		" , ":                                 nil,
	} {
		if jest := wlasneAdresy(lista, "8080"); !slices.Equal(jest, chce) {
			t.Errorf("%q: %q, a miało być %q", lista, jest, chce)
		}
	}
}

func TestZdrowieBezBazy(t *testing.T) {
	dane, h := otworz(t, nowyFolder(t))
	if w := zadanie(t, h, "GET", "/zdrowie", "", nil); w.Code != http.StatusOK {
		t.Errorf("z bazą: status %d", w.Code)
	}
	if err := dane.Zamknij(); err != nil {
		t.Fatal(err)
	}
	if w := zadanie(t, h, "GET", "/zdrowie", "", nil); w.Code != http.StatusServiceUnavailable {
		t.Errorf("bez bazy: status %d", w.Code)
	}
}

func TestListaTablicOdNajnowszej(t *testing.T) {
	t.Parallel()
	dane, h := otworz(t, nowyFolder(t))
	const haslo = "Czerwona-kreda-4826"
	if err := konta.Nowe(dane).ZalozKonto(t.Context(), "Ola", haslo); err != nil {
		t.Fatal(err)
	}
	ola := zaloguj(t, h, "ola", haslo)
	starsza, nowsza := utworz(t, h, ola), utworz(t, h, ola)

	var lista struct {
		Nick    string
		Tablice []struct {
			ID, Nazwa, Rola string
			Utworzono       time.Time
		}
	}
	w := zadanie(t, h, "GET", "/api/tablice", "", ola)
	if err := json.Unmarshal(w.Body.Bytes(), &lista); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	if lista.Nick != "Ola" || len(lista.Tablice) != 2 || lista.Tablice[0].ID != nowsza || lista.Tablice[1].ID != starsza {
		t.Errorf("lista %+v, a miały być tablice %s i %s osoby Ola", lista, nowsza, starsza)
	}
}

func TestLogowanieOdrzucaBledneZadanie(t *testing.T) {
	_, h := otworz(t, nowyFolder(t))
	for nazwa, tresc := range map[string]string{
		"puste":      "",
		"nie JSON":   "nick=ola",
		"zły typ":    `{"nick":1}`,
		"za wielkie": `{"nick":"` + strings.Repeat("a", 5000) + `"}`,
	} {
		if w := zadanie(t, h, "POST", "/api/logowanie", tresc, nil); w.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, a miał być 400", nazwa, w.Code)
		}
	}
}
