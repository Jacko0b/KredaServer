// Package serwer obsługuje HTTP pod jednym adresem: podaje stronę i API Kredy. Nie ma dostępu do bazy.
package serwer

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
)

const czasNaZdrowie = 2 * time.Second

type api struct {
	konta *konta.Konta
}

// Nowy zwraca API razem ze stroną z folderu zbudowanego klienta. Zmiany przyjmuje tylko ze stron
// otwartych pod jednym z własnych adresów, np. "http://localhost:8080".
func Nowy(k *konta.Konta, folderStrony fs.FS, wlasneAdresy []string) (http.Handler, error) {
	klient, err := wczytajStrone(folderStrony)
	if err != nil {
		return nil, fmt.Errorf("folder strony: %w", err)
	}
	a := api{konta: k}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /zdrowie", a.zdrowie)
	mux.HandleFunc("POST /api/tablice", a.utworzTablice)
	mux.HandleFunc("GET /api/tablice/{id}", a.pobierzTablice)
	mux.HandleFunc("GET /api/", http.NotFound) // bez tego nieznane API oddawałoby stronę
	mux.Handle("GET /", klient)
	return zNaglowkami(zmianyTylkoZ(wlasneAdresy, mux)), nil
}

func (a api) zdrowie(w http.ResponseWriter, r *http.Request) {
	ctx, anuluj := context.WithTimeout(r.Context(), czasNaZdrowie)
	defer anuluj()
	if err := a.konta.SprawdzBaze(ctx); err != nil {
		slog.Error("brak połączenia z bazą", "blad", err)
		http.Error(w, "Brak połączenia z bazą", http.StatusServiceUnavailable)
	}
}

func (a api) utworzTablice(w http.ResponseWriter, r *http.Request) {
	id, err := a.konta.UtworzTablice(r.Context())
	if err != nil {
		bladSerwera(w, "tworzenie tablicy", err)
		return
	}
	odpowiedzJSON(w, id.String())
}

func (a api) pobierzTablice(w http.ResponseWriter, r *http.Request) {
	tekst := r.PathValue("id")
	id, err := uuid.Parse(tekst)
	// Parse przyjmuje też zapis w klamrach, z "urn:uuid:" i bez kresek. Tu liczy się tylko zwykły.
	if err != nil || len(tekst) != len(id.String()) {
		http.Error(w, "Błędny identyfikator tablicy", http.StatusBadRequest)
		return
	}
	istnieje, err := a.konta.TablicaIstnieje(r.Context(), id)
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
