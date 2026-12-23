// Testy API na złożonych serwisach i prawdziwej bazie w folderze tymczasowym.

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/serwer"
)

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
	return dane, serwer.Nowy(konta.Nowe(dane), nil)
}

func zapytaj(t *testing.T, h http.Handler, metoda, sciezka string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), metoda, sciezka, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func utworz(t *testing.T, h http.Handler) string {
	t.Helper()
	w := zapytaj(t, h, "POST", "/whiteboards")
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
	_, h := otworz(t)
	id := utworz(t, h)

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
		if w := zapytaj(t, h, "GET", "/whiteboards/"+sciezka); w.Code != chce {
			t.Errorf("%s: status %d, a miał być %d", sciezka, w.Code, chce)
		}
	}
}

func TestObcaStronaNieWolaAPI(t *testing.T) {
	_, h := otworz(t)
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/whiteboards", nil)
	r.Header.Set("Origin", "http://obcy.test")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("status %d, a miał być 403", w.Code)
	}
}

func TestZdrowieBezBazy(t *testing.T) {
	dane, h := otworz(t)
	if w := zapytaj(t, h, "GET", "/zdrowie"); w.Code != http.StatusOK {
		t.Errorf("z bazą: status %d", w.Code)
	}
	if err := dane.Zamknij(); err != nil {
		t.Fatal(err)
	}
	if w := zapytaj(t, h, "GET", "/zdrowie"); w.Code != http.StatusServiceUnavailable {
		t.Errorf("bez bazy: status %d", w.Code)
	}
}
