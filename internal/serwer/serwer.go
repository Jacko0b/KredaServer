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

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
)

const czasNaZdrowie = 2 * time.Second

type api struct {
	konta  *konta.Konta
	strona strona
}

// Nowy zwraca API razem ze stroną z folderu zbudowanego klienta. Zmiany przyjmuje tylko ze stron
// otwartych pod jednym z własnych adresów, np. "http://localhost:8080".
func Nowy(k *konta.Konta, folderStrony fs.FS, wlasneAdresy []string) (http.Handler, error) {
	klient, err := wczytajStrone(folderStrony)
	if err != nil {
		return nil, fmt.Errorf("folder strony: %w", err)
	}
	mux, err := zarejestruj(api{konta: k, strona: klient}.adresy())
	if err != nil {
		return nil, err
	}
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
