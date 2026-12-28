// Wysyłanie, ponowne użycie i pobieranie obrazów tablicy. Pliki i limity należą do pakietu obrazy, a tutaj powstają odpowiedzi HTTP.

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
	{obrazy.ErrZlyOryginal, http.StatusBadRequest, "Skrót oryginału to 64 cyfry szesnastkowe"},
	{obrazy.ErrNiedokonczony, http.StatusBadRequest, "Obraz nie dotarł w całości"},
	{obrazy.ErrInnySkrot, http.StatusBadRequest, "Skrót w adresie nie zgadza się z plikiem"},
	{obrazy.ErrZaDuzy, http.StatusRequestEntityTooLarge, "Plik jest za duży. Może mieć najwyżej 10 MB."},
	{obrazy.ErrNieObraz, http.StatusUnsupportedMediaType, "To nie jest obraz PNG, JPEG, WebP ani GIF"},
	{obrazy.ErrZaDuzoPikseli, http.StatusUnprocessableEntity, "Obraz ma za dużo pikseli. Może mieć najwyżej 50 milionów."},
	{obrazy.ErrZGPS, http.StatusUnprocessableEntity, "Plik zawiera dane o miejscu zrobienia zdjęcia (GPS). Usuń je i wyślij go ponownie."},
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
	dodano := a.dodajObraz(w, r, przepustka, "wysyłanie obrazu", func(ctx context.Context) error {
		return a.obrazy.Przyjmij(ctx, przepustka, r.PathValue("skrot"), r.Body, r.ContentLength)
	})
	if dodano {
		w.WriteHeader(http.StatusNoContent)
	}
}

// uzyjObrazu dodaje na tablicę obraz, który ta osoba już gdzieś ma, więc nie musi go wysyłać.
func (a api) uzyjObrazu(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	var dane struct{ Skrot, Oryginal string }
	if !wczytajJSON(w, r, &dane, "skrot, oryginal") {
		return
	}
	var skrot string
	dodano := a.dodajObraz(w, r, przepustka, "ponowne użycie obrazu", func(ctx context.Context) (err error) {
		skrot, err = a.obrazy.Uzyj(ctx, przepustka, dane.Skrot, dane.Oryginal)
		return err
	})
	if dodano {
		odpowiedzJSON(w, struct {
			Skrot string `json:"skrot"`
		}{skrot})
	}
}

// dodajObraz wykonuje podane dodanie. Treść żądania może przychodzić długo, a obraz ma zostać dodany tylko wtedy, gdy osoba
// ma prawo także na końcu, więc jego utrata kończy ctx. Na odmowę odpowiada samo i zwraca wtedy false.
func (a api) dodajObraz(w http.ResponseWriter, r *http.Request, p konta.Przepustka, co string, dodaj func(ctx context.Context) error) bool {
	ctx, obecnosc, err := a.konta.DopokiMaPrawo(r.Context(), p)
	if err != nil {
		odmowDostepu(w, co, err)
		return false
	}
	defer obecnosc.Wyszla()
	err = dodaj(ctx)
	switch {
	case err == nil:
		return true
	case errors.Is(context.Cause(ctx), context.Canceled):
		odmowDostepu(w, co, konta.ErrBrakTablicy)
	default:
		odmowObrazu(w, co, err)
	}
	return false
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
