// Testy podawania strony: wybór pliku, kompresja i pamiętanie w przeglądarce.

package serwer

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func pobierz(t *testing.T, s strona, sciezka string, naglowki map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), "GET", sciezka, nil)
	for nazwa, wartosc := range naglowki {
		r.Header.Set(nazwa, wartosc)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func przykladowa(t *testing.T) strona {
	t.Helper()
	s, err := wczytajStrone(fstest.MapFS{
		"index.html":         {Data: []byte("start")},
		"assets/a-1234.js":   {Data: []byte(strings.Repeat("kreda ", 100))},
		"assets/b-1234.dane": {Data: []byte("x")},
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestWyborPliku(t *testing.T) {
	s := przykladowa(t)
	for _, p := range []struct {
		sciezka string
		status  int
		pamiec  string
	}{
		{"/", http.StatusOK, "no-cache"},
		{"/index.html", http.StatusOK, "no-cache"},
		{"/whiteboards/abc", http.StatusOK, "no-cache"},
		{"/wersja.2/abc", http.StatusOK, "no-cache"},
		{"/assets/", http.StatusOK, "no-cache"},
		{"/assets/abc", http.StatusOK, "no-cache"},
		{"/assets/a-1234.js", http.StatusOK, "public, max-age=31536000, immutable"},
		{"/assets/nie-ma.js", http.StatusNotFound, ""},
	} {
		w := pobierz(t, s, p.sciezka, nil)
		if w.Code != p.status || w.Header().Get("Cache-Control") != p.pamiec {
			t.Errorf("%s: status %d, Cache-Control %q", p.sciezka, w.Code, w.Header().Get("Cache-Control"))
		}
	}
}

func TestKompresjaTylkoGdyPomaga(t *testing.T) {
	s := przykladowa(t)
	gzip := map[string]string{"Accept-Encoding": "gzip"}
	if w := pobierz(t, s, "/assets/a-1234.js", gzip); w.Header().Get("Content-Encoding") != "gzip" {
		t.Error("duży plik bez kompresji")
	}
	if w := pobierz(t, s, "/assets/b-1234.dane", gzip); w.Header().Get("Content-Encoding") != "" || w.Body.String() != "x" {
		t.Errorf("mały plik: nagłówki %v, treść %q", w.Header(), w.Body)
	}
}

func TestNiezmienionyPlikNieIdzieDrugiRaz(t *testing.T) {
	s := przykladowa(t)
	for _, kodowanie := range []string{"", "gzip"} {
		etag := pobierz(t, s, "/assets/a-1234.js", map[string]string{"Accept-Encoding": kodowanie}).Header().Get("ETag")
		w := pobierz(t, s, "/assets/a-1234.js", map[string]string{"Accept-Encoding": kodowanie, "If-None-Match": etag})
		if w.Code != http.StatusNotModified || w.Body.Len() != 0 {
			t.Errorf("kodowanie %q: status %d, bajtów %d", kodowanie, w.Code, w.Body.Len())
		}
	}
}

func TestPrzyjmujeGzip(t *testing.T) {
	for naglowek, chce := range map[string]bool{
		"":                  false,
		"br":                false,
		"gzip":              true,
		"deflate, GZIP, br": true,
		"br, gzip;q=0.5":    true,
		"gzip; q=0":         false,
		"gzip;q=0.000":      false,
	} {
		if jest := przyjmujeGzip(naglowek); jest != chce {
			t.Errorf("%q: %t, a miało być %t", naglowek, jest, chce)
		}
	}
}

func TestFolderBezStronyZatrzymujeStart(t *testing.T) {
	if _, err := wczytajStrone(fstest.MapFS{"inny.html": {}}); err == nil {
		t.Error("folder bez index.html został przyjęty")
	}
}
