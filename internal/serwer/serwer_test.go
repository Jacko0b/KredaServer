// Testy listy stron, które mogą wołać API. Bazy nie potrzebują.

package serwer

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const zrodloKlienta = "http://klient.test"

func zapytaj(t *testing.T, h http.Handler, metoda, sciezka string, naglowki map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), metoda, sciezka, nil)
	for k, v := range naglowki {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestZrodla(t *testing.T) {
	wykonane := 0
	h := tylkoDozwoloneZrodla(
		[]string{"http://inny.test", " " + zrodloKlienta + "/ ", ""},
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { wykonane++ }),
	)

	for _, zrodlo := range []string{"http://obcy.test", "null", zrodloKlienta + ".obcy.test"} {
		w := zapytaj(t, h, "POST", "/whiteboards", map[string]string{"Origin": zrodlo})
		if w.Code != http.StatusForbidden || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: status %d, nagłówki %v", zrodlo, w.Code, w.Header())
		}
	}
	if wykonane != 0 {
		t.Errorf("wykonane żądania obcych stron: %d", wykonane)
	}

	w := zapytaj(t, h, "POST", "/whiteboards", map[string]string{"Origin": zrodloKlienta})
	if w.Code != http.StatusOK || wykonane != 1 || w.Header().Get("Access-Control-Allow-Origin") != zrodloKlienta {
		t.Errorf("klient: status %d, nagłówki %v", w.Code, w.Header())
	}
	w = zapytaj(t, h, "OPTIONS", "/whiteboards", map[string]string{
		"Origin": zrodloKlienta, "Access-Control-Request-Method": "POST",
	})
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Headers") != "Content-Type" {
		t.Errorf("preflight: status %d, nagłówki %v", w.Code, w.Header())
	}
}
