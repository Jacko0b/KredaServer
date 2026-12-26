// Lista moich tablic, tworzenie nowej, odczyt jednej i zmiana jej nazwy.

package serwer

import (
	"errors"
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
	Uzyto     time.Time `json:"uzyto,omitzero"`
}

func (a api) mojeTablice(w http.ResponseWriter, r *http.Request, osoba konta.Osoba) {
	tablice, err := a.konta.MojeTablice(r.Context(), osoba)
	if err != nil {
		bladSerwera(w, "lista tablic", err)
		return
	}
	lista := make([]wpisListy, len(tablice))
	for i, t := range tablice {
		lista[i] = wpisListy{ID: t.ID, Nazwa: t.Nazwa, Rola: string(t.Rola), Utworzono: t.Utworzono, Uzyto: t.Uzyto}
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

func (a api) zmienNazwe(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	var dane struct{ Nazwa string }
	if !wczytajJSON(w, r, &dane, "nazwa") {
		return
	}
	nazwa, err := a.konta.ZmienNazwe(r.Context(), przepustka, dane.Nazwa)
	bladPola, doPoprawy := errors.AsType[konta.BladPola](err)
	switch {
	case err == nil:
		a.pokoje.OglosNazwe(przepustka)
		odpowiedzJSON(w, struct {
			Nazwa string `json:"nazwa"`
		}{nazwa})
	case doPoprawy:
		odpowiedzBledemPola(w, bladPola)
	default:
		odmowDostepu(w, "zmiana nazwy tablicy", err)
	}
}

type ostatniWidok struct {
	X            int64   `json:"x"`
	Y            int64   `json:"y"`
	Przyblizenie float64 `json:"przyblizenie"`
}

func (a api) pobierzTablice(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	nazwa, rola, err := a.konta.NazwaIRola(r.Context(), przepustka)
	if err != nil {
		bladSerwera(w, "odczyt tablicy", err)
		return
	}
	zapamietany, err := a.konta.OstatniWidok(r.Context(), przepustka)
	if err != nil {
		bladSerwera(w, "odczyt ostatniego widoku", err)
		return
	}
	var widok *ostatniWidok
	if zapamietany != nil {
		widok = &ostatniWidok{zapamietany.X, zapamietany.Y, zapamietany.Przyblizenie}
	}
	odpowiedzJSON(w, struct {
		Nazwa        string        `json:"nazwa"`
		Rola         string        `json:"rola"`
		Nick         string        `json:"nick"`
		OstatniWidok *ostatniWidok `json:"ostatniWidok,omitempty"`
	}{nazwa, rola, przepustka.Nick(), widok})
}
