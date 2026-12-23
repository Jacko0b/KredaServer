// Logowanie i wylogowanie: klucz sesji podróżuje tylko w ciasteczku.

package serwer

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
)

const (
	// Przedrostek __Host- sprawia, że przeglądarka przyjmie ciasteczko tylko z Secure, Path=/ i bez Domain.
	nazwaCiasteczka = "__Host-kreda"
	// O końcu sesji decyduje serwer, więc ciasteczko żyje tak długo, jak pozwalają przeglądarki.
	waznoscCiasteczka = 400 * 24 * time.Hour
	najwiekszeZadanie = 4 << 10 // bajtów, nick i hasło mieszczą się z dużym zapasem
)

func (a api) zaloguj(w http.ResponseWriter, r *http.Request) {
	var dane struct{ Nick, Haslo string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, najwiekszeZadanie)).Decode(&dane); err != nil {
		http.Error(w, "Oczekiwany JSON z polami nick i haslo", http.StatusBadRequest)
		return
	}
	nadawca, _ := netip.ParseAddrPort(r.RemoteAddr) // błędny da pusty adres, a takie próby liczą się razem
	klucz, err := a.konta.Zaloguj(r.Context(), dane.Nick, dane.Haslo, nadawca.Addr())

	zaDuzo, czekaj := errors.AsType[konta.ZaDuzoProb](err)
	switch {
	case err == nil:
		ustawCiasteczko(w, klucz, int(waznoscCiasteczka.Seconds()))
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, konta.ErrZleDane):
		odnotujNieudane()
		http.Error(w, "Nieprawidłowy nick lub hasło", http.StatusUnauthorized)
	case czekaj:
		odnotujNieudane()
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(zaDuzo.Za.Seconds()))))
		http.Error(w, "Za dużo prób logowania", http.StatusTooManyRequests)
	case r.Context().Err() != nil: // przeglądarka rozłączyła się w trakcie czekania
	default:
		bladSerwera(w, "logowanie", err)
	}
}

func (a api) wyloguj(w http.ResponseWriter, r *http.Request, osoba konta.Osoba) {
	if err := a.konta.Wyloguj(r.Context(), osoba); err != nil {
		bladSerwera(w, "wylogowanie", err)
		return
	}
	ustawCiasteczko(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// odnotujNieudane zostawia ślad, po którym właściciel widzi, że ktoś zgaduje hasła. Celowo bez nicku.
func odnotujNieudane() {
	slog.Warn("nieudane logowanie", "zdarzenie", "logowanie_nieudane")
}

// ustawCiasteczko zapisuje klucz na podany czas w sekundach. Ujemny czas usuwa ciasteczko.
func ustawCiasteczko(w http.ResponseWriter, klucz string, czas int) {
	http.SetCookie(w, &http.Cookie{
		Name:     nazwaCiasteczka,
		Value:    klucz,
		Path:     "/",
		MaxAge:   czas,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func kluczSesji(r *http.Request) string {
	ciasteczko, err := r.Cookie(nazwaCiasteczka)
	if err != nil { // jedyny błąd to brak ciasteczka
		return ""
	}
	return ciasteczko.Value
}
