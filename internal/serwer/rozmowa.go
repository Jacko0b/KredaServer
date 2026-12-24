// Przyjęcie połączenia WebSocket. Samą rozmowę prowadzi pakiet pokoj.

package serwer

import (
	"net/http"

	"github.com/coder/websocket"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
)

func (a api) rozmowa(w http.ResponseWriter, r *http.Request, przepustka konta.Przepustka) {
	ctx, wyszedl, err := a.konta.DopokiMaPrawo(r.Context(), przepustka)
	if err != nil {
		odmowDostepu(w, "wejście do pokoju", err)
		return
	}
	defer wyszedl()
	// Origin sprawdza już zmianyTylkoZ, według tej samej listy adresów co przy zmianach. Biblioteka porównałaby go
	// z nagłówkiem Host, który za proxy może być inny.
	polaczenie, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return // odpowiedź wysłała już biblioteka
	}
	a.pokoje.Rozmawiaj(ctx, przepustka, polaczenie)
}
