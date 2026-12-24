// Zaproszenia i członkowie tablicy oraz wejście z zaproszenia. Klucz przychodzi zawsze w treści żądania, bo adres
// może trafić do cudzego dziennika.

package serwer

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
)

type wpisZaproszenia struct {
	ID      int64     `json:"id"`
	Miejsca int       `json:"miejsca"`
	Wolne   int       `json:"wolne"`
	Wygasa  time.Time `json:"wygasa"`
}

type wpisCzlonka struct {
	ID   int64  `json:"id"`
	Nick string `json:"nick"`
	Rola string `json:"rola"`
}

func (a api) zapros(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	var dane struct{ Osoby int }
	if !wczytajJSON(w, r, &dane, "osoby") {
		return
	}
	id, klucz, err := a.konta.Zapros(r.Context(), przepustka, dane.Osoby)
	if errors.Is(err, konta.ErrLiczbaMiejsc) {
		http.Error(w, "Zaproszenie może być dla 1 do 10 osób", http.StatusBadRequest)
		return
	}
	if err != nil {
		bladSerwera(w, "tworzenie zaproszenia", err)
		return
	}
	odpowiedzJSON(w, struct {
		ID    int64  `json:"id"`
		Klucz string `json:"klucz"`
	}{id, klucz})
}

func (a api) zaproszenia(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	zaproszenia, err := a.konta.Zaproszenia(r.Context(), przepustka)
	if err != nil {
		bladSerwera(w, "lista zaproszeń", err)
		return
	}
	lista := make([]wpisZaproszenia, len(zaproszenia))
	for i, z := range zaproszenia {
		lista[i] = wpisZaproszenia(z)
	}
	odpowiedzJSON(w, lista)
}

func (a api) cofnijZaproszenie(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	id, err := strconv.ParseInt(r.PathValue("zaproszenie"), 10, 64)
	if err != nil {
		http.Error(w, "Błędny identyfikator zaproszenia", http.StatusBadRequest)
		return
	}
	if err := a.konta.CofnijZaproszenie(r.Context(), przepustka, id); err != nil {
		bladSerwera(w, "cofanie zaproszenia", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a api) czlonkowie(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	czlonkowie, err := a.konta.Czlonkowie(r.Context(), przepustka)
	if err != nil {
		bladSerwera(w, "lista członków", err)
		return
	}
	lista := make([]wpisCzlonka, len(czlonkowie))
	for i, c := range czlonkowie {
		lista[i] = wpisCzlonka{ID: c.Konto, Nick: c.Nick, Rola: string(c.Rola)}
	}
	odpowiedzJSON(w, lista)
}

func (a api) usunCzlonka(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	konto, err := strconv.ParseInt(r.PathValue("konto"), 10, 64)
	if err != nil {
		http.Error(w, "Błędny identyfikator osoby", http.StatusBadRequest)
		return
	}
	err = a.konta.UsunCzlonka(r.Context(), przepustka, konto)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, konta.ErrWlascicielZostaje):
		http.Error(w, "Właściciela nie można usunąć", http.StatusConflict)
	default:
		bladSerwera(w, "usuwanie członka", err)
	}
}

func (a api) dolacz(w http.ResponseWriter, r *http.Request, osoba konta.Osoba) {
	var dane struct{ Klucz string }
	if !wczytajJSON(w, r, &dane, "klucz") {
		return
	}
	tablica, err := a.konta.Dolacz(r.Context(), osoba, dane.Klucz)
	switch {
	case err == nil:
		odpowiedzJSON(w, tablica)
	case errors.Is(err, konta.ErrZaproszenie):
		zaproszenieNieDziala(w)
	default:
		bladSerwera(w, "dołączanie do tablicy", err)
	}
}

func (a api) zalozKonto(w http.ResponseWriter, r *http.Request) {
	var dane struct{ Klucz, Nick, Haslo string }
	if !wczytajJSON(w, r, &dane, "klucz, nick i haslo") {
		return
	}
	tablica, sesja, err := a.konta.ZalozKontoZZaproszenia(r.Context(), dane.Klucz, dane.Nick, dane.Haslo)
	bladPola, doPoprawy := errors.AsType[konta.BladPola](err)
	switch {
	case err == nil:
		zacznijSesje(w, sesja)
		odpowiedzJSON(w, tablica)
	case errors.Is(err, konta.ErrZaproszenie):
		zaproszenieNieDziala(w)
	case doPoprawy:
		odpowiedzJSONZeStatusem(w, http.StatusUnprocessableEntity, struct {
			Pole  string `json:"pole"`
			Powod string `json:"powod"`
		}{bladPola.Pole, bladPola.Powod})
	case r.Context().Err() != nil: // przeglądarka rozłączyła się w trakcie czekania
	default:
		bladSerwera(w, "zakładanie konta", err)
	}
}

func zaproszenieNieDziala(w http.ResponseWriter) {
	http.Error(w, "To zaproszenie nie działa", http.StatusNotFound)
}
