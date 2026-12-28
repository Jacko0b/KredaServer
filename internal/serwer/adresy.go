// Tabela wszystkich adresów HTTP razem z prawem, którego wymagają. Nowy adres dopisuje się tylko tutaj.

package serwer

import (
	"errors"
	"fmt"
	"net/http"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
)

type adres struct {
	wzorzec string
	obsluga chroniona
}

// chroniona to obsługa razem ze sprawdzeniem prawa. Tworzą ją tylko kazdy, zalogowany, czlonek i wlasciciel, więc
// zwykłej funkcji nie da się wpisać do tabeli, a pominiętą odrzuca zarejestruj.
type chroniona struct {
	handler http.Handler
}

func (a api) adresy() []adres {
	return []adres{
		{"GET /zdrowie", kazdy(a.zdrowie)},
		{"POST /api/logowanie", kazdy(a.zaloguj)},
		{"DELETE /api/logowanie", a.zalogowany(a.wyloguj)},
		{"POST /api/konta", kazdy(a.zalozKonto)}, // wymaga zaproszenia, które sprawdza pakiet konta
		{"POST /api/dolaczenie", a.zalogowany(a.dolacz)},
		{"GET /api/tablice", a.zalogowany(a.mojeTablice)},
		{"POST /api/tablice", a.zalogowany(a.utworzTablice)},
		{"GET /api/tablice/{id}", a.czlonek(a.pobierzTablice)},
		{"PATCH /api/tablice/{id}", a.czlonek(a.zmienNazwe)},
		{"GET /api/tablice/{id}/ws", a.czlonek(a.rozmowa)},
		{"GET /api/tablice/{id}/obrazy/{skrot}", a.czlonek(a.pobierzObraz)}, // obejmuje też HEAD
		{"POST /api/tablice/{id}/obrazy/{skrot}", a.czlonek(a.uzyjObrazu)},
		{"PUT /api/tablice/{id}/obrazy/{skrot}", a.czlonek(a.wyslijObraz)},
		{"GET /api/tablice/{id}/zaproszenia", a.wlasciciel(a.zaproszenia)},
		{"POST /api/tablice/{id}/zaproszenia", a.wlasciciel(a.zapros)},
		{"DELETE /api/tablice/{id}/zaproszenia/{zaproszenie}", a.wlasciciel(a.cofnijZaproszenie)},
		{"GET /api/tablice/{id}/czlonkowie", a.wlasciciel(a.czlonkowie)},
		{"DELETE /api/tablice/{id}/czlonkowie/{konto}", a.wlasciciel(a.usunCzlonka)},
		{"GET /api/", kazdy(http.NotFound)}, // bez tego nieznane API oddawałoby stronę
		{"GET /", kazdy(a.strona.ServeHTTP)},
	}
}

// Wzorce zwraca wszystkie adresy z tabeli, np. "GET /api/tablice/{id}".
func Wzorce() []string {
	var wzorce []string
	for _, a := range (api{}).adresy() {
		wzorce = append(wzorce, a.wzorzec)
	}
	return wzorce
}

func zarejestruj(adresy []adres) (*http.ServeMux, error) {
	mux := http.NewServeMux()
	for _, a := range adresy {
		if a.obsluga.handler == nil {
			return nil, fmt.Errorf("adres %q nie ma podanego prawa", a.wzorzec)
		}
		mux.Handle(a.wzorzec, a.obsluga.handler)
	}
	return mux, nil
}

// kazdy otwiera adres także dla niezalogowanych.
func kazdy(obsluz http.HandlerFunc) chroniona {
	return chroniona{obsluz}
}

// zalogowany wpuszcza osobę z ważną sesją.
func (a api) zalogowany(obsluz func(http.ResponseWriter, *http.Request, konta.Osoba)) chroniona {
	return chroniona{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Odpowiedź dotyczy tej osoby, więc przeglądarka nie może jej pokazać następnej.
		w.Header().Set("Cache-Control", "no-store")
		osoba, err := a.konta.Rozpoznaj(r.Context(), kluczSesji(r))
		if err != nil {
			odmowDostepu(w, "sprawdzanie sesji", err)
			return
		}
		obsluz(w, r, osoba)
	})}
}

// czlonek wpuszcza członka tablicy {id} z adresu i daje obsłudze przepustkę zamiast identyfikatora.
func (a api) czlonek(obsluz func(http.ResponseWriter, *http.Request, konta.Przepustka)) chroniona {
	return a.zalogowany(func(w http.ResponseWriter, r *http.Request, osoba konta.Osoba) {
		tekst := r.PathValue("id")
		id, err := uuid.Parse(tekst)
		// Parse przyjmuje też zapis w klamrach, z "urn:uuid:" i bez kresek. Tu liczy się tylko zwykły.
		if err != nil || len(tekst) != len(id.String()) {
			http.Error(w, "Błędny identyfikator tablicy", http.StatusBadRequest)
			return
		}
		przepustka, err := a.konta.WydajPrzepustke(r.Context(), osoba, id)
		if err != nil {
			odmowDostepu(w, "sprawdzanie praw do tablicy", err)
			return
		}
		obsluz(w, r, przepustka)
	})
}

// odmowDostepu odpowiada na brak sesji albo prawa do tablicy, a na każdy inny błąd kodem 500.
func odmowDostepu(w http.ResponseWriter, co string, err error) {
	switch {
	case errors.Is(err, konta.ErrBrakSesji):
		http.Error(w, "Zaloguj się", http.StatusUnauthorized)
	case errors.Is(err, konta.ErrBrakTablicy):
		http.Error(w, "Nie ma takiej tablicy", http.StatusNotFound)
	default:
		bladSerwera(w, co, err)
	}
}

// wlasciciel wpuszcza właściciela tablicy {id}. Zwykły członek i tak wie, że ona istnieje, więc dostaje 403, a nie 404.
func (a api) wlasciciel(obsluz func(http.ResponseWriter, *http.Request, konta.Przepustka)) chroniona {
	return a.czlonek(func(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
		if !przepustka.Wlasciciel() {
			http.Error(w, "To może zrobić tylko właściciel tablicy", http.StatusForbidden)
			return
		}
		obsluz(w, r, przepustka)
	})
}
