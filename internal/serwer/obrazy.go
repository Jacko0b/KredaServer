// Wysyłanie i pobieranie obrazów tablicy. Pliki i limity należą do pakietu obrazy, a tutaj powstają odpowiedzi HTTP.

package serwer

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/obrazy"
)

var odmowyObrazu = []struct {
	powod  error
	status int
	zdanie string
}{
	{obrazy.ErrBrakObrazu, http.StatusNotFound, "Nie ma takiego obrazu"},
	{obrazy.ErrNiedokonczony, http.StatusBadRequest, "Obraz nie dotarł w całości"},
	{obrazy.ErrInnySkrot, http.StatusBadRequest, "Skrót w adresie nie zgadza się z plikiem"},
	{obrazy.ErrZaDuzy, http.StatusRequestEntityTooLarge, "Plik jest za duży. Może mieć najwyżej 10 MB."},
	{obrazy.ErrNieObraz, http.StatusUnsupportedMediaType, "To nie jest obraz PNG, JPEG, WebP ani GIF"},
	{obrazy.ErrZaDuzoPikseli, http.StatusUnprocessableEntity, "Obraz ma za dużo pikseli. Może mieć najwyżej 50 milionów."},
	{obrazy.ErrZMiejscem, http.StatusUnprocessableEntity, "Plik zawiera dane o miejscu zrobienia zdjęcia (GPS). Usuń je i wyślij go ponownie."},
	{obrazy.ErrZaDuzoNaraz, http.StatusTooManyRequests, "Wysyłasz za dużo obrazów naraz. Poczekaj, aż poprzednie się wyślą."},
	{obrazy.ErrBrakMiejsca, http.StatusInsufficientStorage, "Na serwerze nie ma już miejsca na obrazy"},
}

func odmowObrazu(w http.ResponseWriter, co string, err error) {
	for _, o := range odmowyObrazu {
		if errors.Is(err, o.powod) {
			http.Error(w, o.zdanie, o.status)
			return
		}
	}
	bladSerwera(w, co, err)
}

func (a api) wyslijObraz(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	// Treść może przychodzić długo, a obraz ma zostać dodany tylko wtedy, gdy osoba ma prawo także na końcu.
	ctx, obecnosc, err := a.konta.DopokiMaPrawo(r.Context(), przepustka)
	if err != nil {
		odmowDostepu(w, "początek wysyłania obrazu", err)
		return
	}
	defer obecnosc.Wyszla()
	err = a.obrazy.Przyjmij(ctx, przepustka, r.PathValue("skrot"), r.Body, r.ContentLength)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(context.Cause(ctx), context.Canceled):
		odmowDostepu(w, "wysyłanie obrazu", konta.ErrBrakTablicy)
	default:
		odmowObrazu(w, "wysyłanie obrazu", err)
	}
}

// pobierzObraz obsługuje też HEAD, czyli pytanie, czy obraz jest już na tej tablicy.
func (a api) pobierzObraz(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	skrot := r.PathValue("skrot")
	plik, typ, err := a.obrazy.Otworz(r.Context(), przepustka, skrot)
	if err != nil {
		odmowObrazu(w, "odczyt obrazu", err)
		return
	}
	defer func() { _ = plik.Close() }()
	// Przeglądarka może zatrzymać obraz, ale przed każdym użyciem pyta serwer, a on znów sprawdza prawo.
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", `"`+skrot+`"`)
	w.Header().Set("Content-Type", typ)
	http.ServeContent(w, r, "", time.Time{}, plik)
}
