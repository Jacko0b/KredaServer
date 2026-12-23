// Package serwer zawiera API Kredy i dostęp do bazy.
package serwer

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
)

const czasNaZdrowie = 2 * time.Second

type api struct {
	baza *pgxpool.Pool
}

// Nowy zwraca API, które przeglądarka może wywołać tylko ze stron z listy dozwolonych źródeł.
func Nowy(baza *pgxpool.Pool, dozwoloneZrodla []string) http.Handler {
	a := api{baza: baza}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /zdrowie", a.zdrowie)
	mux.HandleFunc("POST /whiteboards", a.utworzTablice)
	mux.HandleFunc("GET /whiteboards/{id}", a.pobierzTablice)
	return tylkoDozwoloneZrodla(dozwoloneZrodla, mux)
}

func (a api) zdrowie(w http.ResponseWriter, r *http.Request) {
	ctx, anuluj := context.WithTimeout(r.Context(), czasNaZdrowie)
	defer anuluj()
	if err := a.baza.Ping(ctx); err != nil {
		slog.Error("brak połączenia z bazą", "blad", err)
		http.Error(w, "Brak połączenia z bazą", http.StatusServiceUnavailable)
	}
}

func (a api) utworzTablice(w http.ResponseWriter, r *http.Request) {
	id := uuid.NewV4().String()
	if _, err := a.baza.Exec(r.Context(), "INSERT INTO whiteboards (id) VALUES ($1)", id); err != nil {
		bladSerwera(w, "tworzenie tablicy", err)
		return
	}
	odpowiedzJSON(w, id)
}

func (a api) pobierzTablice(w http.ResponseWriter, r *http.Request) {
	tekst := r.PathValue("id")
	id, err := uuid.Parse(tekst)
	// Parse przyjmuje też zapis w klamrach, z "urn:uuid:" i bez kresek. Tu liczy się tylko zwykły.
	if err != nil || len(tekst) != len(id.String()) {
		http.Error(w, "Błędny identyfikator tablicy", http.StatusBadRequest)
		return
	}
	var istnieje bool
	err = a.baza.QueryRow(r.Context(), "SELECT EXISTS (SELECT FROM whiteboards WHERE id = $1)", id.String()).Scan(&istnieje)
	if err != nil {
		bladSerwera(w, "odczyt tablicy", err)
		return
	}
	if !istnieje {
		http.Error(w, "Nie ma takiej tablicy", http.StatusNotFound)
		return
	}
	odpowiedzJSON(w, id.String())
}

// tylkoDozwoloneZrodla obsługuje CORS. Żądania z obcych stron odrzuca, zanim cokolwiek zrobią,
// bo sam brak nagłówków CORS ukrywa odpowiedź, ale nie powstrzymuje prostego POST-a.
func tylkoDozwoloneZrodla(zrodla []string, dalej http.Handler) http.Handler {
	dozwolone := make([]string, 0, len(zrodla))
	for _, z := range zrodla {
		if z = strings.TrimRight(strings.TrimSpace(z), "/"); z != "" {
			dozwolone = append(dozwolone, z)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		zrodlo := r.Header.Get("Origin")
		if zrodlo == "" { // spoza przeglądarki
			dalej.ServeHTTP(w, r)
			return
		}
		if !slices.Contains(dozwolone, zrodlo) {
			http.Error(w, "Niedozwolone źródło", http.StatusForbidden)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", zrodlo)
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		dalej.ServeHTTP(w, r)
	})
}

func odpowiedzJSON(w http.ResponseWriter, dane any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(dane); err != nil {
		slog.Warn("nie udało się wysłać odpowiedzi", "blad", err)
	}
}

func bladSerwera(w http.ResponseWriter, co string, err error) {
	slog.Error(co, "blad", err)
	http.Error(w, "Błąd serwera", http.StatusInternalServerError)
}
