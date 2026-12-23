// Testy API na złożonych serwisach i prawdziwej bazie w folderze tymczasowym.

package main

import (
	"encoding/json"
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
	"github.com/KredaWhiteboard/KredaServer/internal/serwer"
)

const wlasnyAdres = "http://kreda.test"

func otworz(t *testing.T) (*magazyn.Magazyn, http.Handler) {
	t.Helper()
	dane, err := magazyn.Otworz(t.Context(), filepath.Join(t.TempDir(), "dane"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := dane.Zamknij(); err != nil {
			t.Error(err)
		}
	})
	strona := fstest.MapFS{"index.html": {Data: []byte("strona")}}
	h, err := serwer.Nowy(konta.Nowe(dane), strona, []string{wlasnyAdres})
	if err != nil {
		t.Fatal(err)
	}
	return dane, h
}

func zapytaj(t *testing.T, h http.Handler, metoda, sciezka, zrodlo string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), metoda, sciezka, nil)
	r.Header.Set("Origin", zrodlo)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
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
	dane, h := otworz(t)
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
	_, h := otworz(t)
	if w := zapytaj(t, h, "POST", "/api/tablice", "http://obcy.test"); w.Code != http.StatusForbidden {
		t.Errorf("status %d, a miał być 403", w.Code)
	}
}

func TestStronaNieZaslaniaAPI(t *testing.T) {
	_, h := otworz(t)
	if w := zapytaj(t, h, "GET", "/tablica/abc", wlasnyAdres); w.Code != http.StatusOK || w.Body.String() != "strona" {
		t.Errorf("trasa strony: status %d, treść %q", w.Code, w.Body)
	}
	if w := zapytaj(t, h, "GET", "/api/nie-ma", wlasnyAdres); w.Code != http.StatusNotFound {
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
	dane, h := otworz(t)
	if w := zapytaj(t, h, "GET", "/zdrowie", wlasnyAdres); w.Code != http.StatusOK {
		t.Errorf("z bazą: status %d", w.Code)
	}
	if err := dane.Zamknij(); err != nil {
		t.Fatal(err)
	}
	if w := zapytaj(t, h, "GET", "/zdrowie", wlasnyAdres); w.Code != http.StatusServiceUnavailable {
		t.Errorf("bez bazy: status %d", w.Code)
	}
}

func TestListaTablicOdNajnowszej(t *testing.T) {
	t.Parallel()
	dane, h := otworz(t)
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
	_, h := otworz(t)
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
