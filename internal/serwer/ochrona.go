// Ochrona wspólna dla wszystkich adresów: nagłówki bezpieczeństwa i odmowa zmian z obcych stron.

package serwer

import (
	"net/http"
	"slices"
)

// Trzy ostatnie dyrektywy trzeba podać osobno, bo default-src ich nie obejmuje.
const politykaTresci = "default-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

func zNaglowkami(dalej http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", politykaTresci)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		dalej.ServeHTTP(w, r)
	})
}

// zmianyTylkoZ przepuszcza odczyt, a każde inne żądanie tylko z nagłówkiem Origin z listy. WebSocket zaczyna się od GET,
// ale pozwala zmieniać, więc nie jest odczytem. Przeglądarka zawsze wysyła przy nich Origin, więc jego brak też oznacza odmowę.
func zmianyTylkoZ(adresy []string, dalej http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		odczyt := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
		zmianaProtokolu := len(r.Header.Values("Upgrade")) > 0
		if (!odczyt || zmianaProtokolu) && !slices.Contains(adresy, r.Header.Get("Origin")) {
			http.Error(w, "Zmiany są przyjmowane tylko ze strony Kredy", http.StatusForbidden)
			return
		}
		dalej.ServeHTTP(w, r)
	})
}
