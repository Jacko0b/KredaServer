// Przyjęcie połączenia WebSocket. Samą rozmowę prowadzi pakiet pokoj.

package serwer

import (
	"net/http"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/pokoj"
)

func (a api) rozmowa(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	ctx, obecnosc, err := a.konta.DopokiMaPrawo(r.Context(), przepustka)
	if err != nil {
		odmowDostepu(w, "wejście do pokoju", err)
		return
	}
	defer obecnosc.Wyszla()
	// Origin sprawdza już zmianyTylkoZ, według tej samej listy adresów co przy zmianach.
	polaczenie, err := pokoj.Przyjmij(w, r)
	if err != nil {
		return // odpowiedź jest już wysłana
	}
	a.pokoje.Rozmawiaj(ctx, przepustka, polaczenie, pokoj.Sluchacz{
		OdezwalaSie: obecnosc.OdezwalaSie,
		Patrzy:      obecnosc.Patrzy,
		Konczy:      obecnosc.Wyszla,
	})
}
