// Testy odmowy zmian z obcych stron.

package serwer

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestZmianyTylkoZWlasnychAdresow(t *testing.T) {
	const wlasny = "http://kreda.test"
	h := zmianyTylkoZ([]string{"http://druga.test", wlasny}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, p := range []struct {
		metoda, zrodlo string
		chce           int
	}{
		{"POST", wlasny, http.StatusNoContent},
		{"DELETE", "http://druga.test", http.StatusNoContent},
		{"POST", "http://obcy.test", http.StatusForbidden},
		{"PATCH", wlasny + ".obcy.test", http.StatusForbidden},
		{"PUT", "null", http.StatusForbidden},
		{"POST", "", http.StatusForbidden},
		{"GET", "http://obcy.test", http.StatusNoContent},
		{"GET", "", http.StatusNoContent},
	} {
		r := httptest.NewRequestWithContext(t.Context(), p.metoda, "/", nil)
		if p.zrodlo != "" {
			r.Header.Set("Origin", p.zrodlo)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != p.chce {
			t.Errorf("%s z %q: status %d, a miał być %d", p.metoda, p.zrodlo, w.Code, p.chce)
		}
	}
}
