// Lista moich tablic, tworzenie nowej i odczyt jednej.

package serwer

import (
	"net/http"
	"time"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
)

type wpisListy struct {
	ID        uuid.UUID `json:"id"`
	Nazwa     string    `json:"nazwa"`
	Rola      string    `json:"rola"`
	Utworzono time.Time `json:"utworzono"`
}

func (a api) mojeTablice(w http.ResponseWriter, r *http.Request, osoba konta.Osoba) {
	tablice, err := a.konta.MojeTablice(r.Context(), osoba)
	if err != nil {
		bladSerwera(w, "lista tablic", err)
		return
	}
	lista := make([]wpisListy, len(tablice))
	for i, t := range tablice {
		lista[i] = wpisListy{ID: t.ID, Nazwa: t.Nazwa, Rola: string(t.Rola), Utworzono: t.Utworzono}
	}
	odpowiedzJSON(w, struct {
		Nick    string      `json:"nick"`
		Tablice []wpisListy `json:"tablice"`
	}{osoba.Nick(), lista})
}

func (a api) utworzTablice(w http.ResponseWriter, r *http.Request, osoba konta.Osoba) {
	id, err := a.konta.UtworzTablice(r.Context(), osoba)
	if err != nil {
		bladSerwera(w, "tworzenie tablicy", err)
		return
	}
	odpowiedzJSON(w, id)
}

func (a api) pobierzTablice(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	nazwa, rola, err := a.konta.NazwaIRola(r.Context(), przepustka)
	if err != nil {
		bladSerwera(w, "odczyt tablicy", err)
		return
	}
	odpowiedzJSON(w, struct {
		Nazwa string `json:"nazwa"`
		Rola  string `json:"rola"`
		Nick  string `json:"nick"`
	}{nazwa, rola, przepustka.Nick()})
}
