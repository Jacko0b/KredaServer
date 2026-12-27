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
	"github.com/KredaWhiteboard/KredaServer/internal/obrazy"
	"github.com/KredaWhiteboard/KredaServer/internal/pokoj"
)

const (
	czasNaZdrowie     = 2 * time.Second
	najwiekszeZadanie = 4 << 10 // bajtów, nick, hasło i klucz mieszczą się z dużym zapasem
)

type api struct {
	konta  *konta.Konta
	pokoje *pokoj.Pokoje
	obrazy *obrazy.Obrazy
	strona strona
}

// Nowy zwraca API razem ze stroną z folderu zbudowanego klienta. Zmiany i WebSocket przyjmuje tylko ze stron
// otwartych pod jednym z własnych adresów, np. "http://localhost:8080".
func Nowy(k *konta.Konta, pokoje *pokoj.Pokoje, pliki *obrazy.Obrazy, folderStrony fs.FS, wlasneAdresy []string) (http.Handler, error) {
	klient, err := wczytajStrone(folderStrony)
	if err != nil {
		return nil, fmt.Errorf("folder strony: %w", err)
	}
	mux, err := zarejestruj(api{konta: k, pokoje: pokoje, obrazy: pliki, strona: klient}.adresy())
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

// wczytajJSON odczytuje treść żądania, a gdy to nie jest taki JSON, sama odpowiada kodem 400 i zwraca false.
func wczytajJSON(w http.ResponseWriter, r *http.Request, dane any, pola string) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, najwiekszeZadanie)).Decode(dane); err != nil {
		http.Error(w, "Oczekiwany JSON z polami: "+pola, http.StatusBadRequest)
		return false
	}
	return true
}

func odpowiedzJSON(w http.ResponseWriter, dane any) {
	odpowiedzJSONZeStatusem(w, http.StatusOK, dane)
}

func odpowiedzJSONZeStatusem(w http.ResponseWriter, status int, dane any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(dane); err != nil {
		slog.Warn("nie udało się wysłać odpowiedzi", "blad", err)
	}
}

// odpowiedzBledemPola mówi, które pole formularza trzeba poprawić i dlaczego.
func odpowiedzBledemPola(w http.ResponseWriter, blad konta.BladPola) {
	odpowiedzJSONZeStatusem(w, http.StatusUnprocessableEntity, struct {
		Pole  string `json:"pole"`
		Powod string `json:"powod"`
	}{blad.Pole, blad.Powod})
}

func bladSerwera(w http.ResponseWriter, co string, err error) {
	slog.Error(co, "blad", err)
	http.Error(w, "Błąd serwera", http.StatusInternalServerError)
}
