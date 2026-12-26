// Test tego, co Sluchacz dowiaduje się o widoku karty.

package pokoj

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestSluchaczDostajeSrodekWidokuIChwileDzialaniaPrzedKoncemRozmowy(t *testing.T) {
	p, przepustka := nowePokoje(t)
	var zdarzenia []string // Sluchacza nie wolno wołać naraz, więc wyścig wykryłby -race
	var srodek [2]int64
	var przyblizenie float64
	var kiedy time.Time
	sluchacz := Sluchacz{
		OdezwalaSie: func() {},
		Patrzy: func(x, y int64, p float64, k time.Time) {
			zdarzenia = append(zdarzenia, "patrzy")
			srodek, przyblizenie, kiedy = [2]int64{x, y}, p, k
		},
		Konczy: func() { zdarzenia = append(zdarzenia, "konczy") },
	}
	koniec := make(chan struct{})
	serwer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(koniec)
		polaczenie, err := Przyjmij(w, r)
		if err != nil {
			t.Error(err)
			return
		}
		p.Rozmawiaj(t.Context(), przepustka, polaczenie, sluchacz)
	}))
	defer serwer.Close()
	polaczenie, _, err := websocket.Dial(t.Context(), serwer.URL, nil) //nolint:bodyclose // biblioteka zamyka treść sama
	sprawdz(t, err)
	polaczenie.SetReadLimit(-1)

	przed := time.Now()
	for _, wiadomosc := range []string{
		`{"typ":"widok","x":100,"y":-200,"szerokosc":3000,"wysokosc":1000,"przyblizenie":1.5,"temu":60000}`,
		`{"typ":"widok","x":7,"y":7,"szerokosc":10,"wysokosc":10}`, // bez przybliżenia nie ma czego zapamiętać
	} {
		sprawdz(t, polaczenie.Write(t.Context(), websocket.MessageText, []byte(wiadomosc)))
	}
	go func() { // przeglądarka odbiera, więc odpowie na pożegnanie
		for {
			if _, _, err := polaczenie.Read(t.Context()); err != nil {
				return
			}
		}
	}()
	sprawdz(t, polaczenie.Close(websocket.StatusNormalClosure, ""))
	<-koniec

	if len(zdarzenia) != 2 || zdarzenia[0] != "patrzy" || zdarzenia[1] != "konczy" {
		t.Fatalf("zdarzenia: %v", zdarzenia)
	}
	if srodek != [2]int64{1600, 300} || przyblizenie != 1.5 {
		t.Errorf("środek %v, przybliżenie %v", srodek, przyblizenie)
	}
	if dawno := przed.Sub(kiedy); dawno > time.Minute || dawno < 50*time.Second {
		t.Errorf("działanie %v przed wysłaniem, a miało być minutę", dawno)
	}
}
