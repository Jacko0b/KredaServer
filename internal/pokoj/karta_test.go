// Testy karty: kiedy uznaje, że osoba używa tablicy, i jak daje przeglądarce znać, że połączenie działa.

package pokoj

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"
)

func TestUzyciemJestTylkoDzialanieOsoby(t *testing.T) {
	t.Parallel()
	widok := func(temu int) string {
		return fmt.Sprintf(`{"typ":"widok","x":0,"y":0,"szerokosc":300,"wysokosc":200,"temu":%d}`, temu)
	}
	p, przepustka := nowePokoje(t)
	b := polacz(t, p, przepustka)
	for _, krok := range []struct {
		nazwa, wiadomosc string
		uzycia           int64
	}{
		{"prośba o kawałki", patrzTu, 0},
		{"widok minutę po działaniu", widok(60_000), 0},
		{"błędna wiadomość", `{"typ":"kursor","x":"1","y":0}`, 0},
		{"widok tuż przed upływem minuty", widok(59_999), 1},
		{"kursor", `{"typ":"kursor","x":0,"y":0}`, 1},
		{"punkty", `{"typ":"punkty","id":"1b4e28ba-2fa1-41d2-883f-0016d3cca427","x":0,"y":0,"przesuniecia":[],"kolor":"#000000","grubosc":40,"krycie":100}`, 1},
		{"porzucenie kreski", `{"typ":"porzuc","id":"1b4e28ba-2fa1-41d2-883f-0016d3cca427"}`, 1},
		{"laser", `{"typ":"laser","x":0,"y":0,"przesuniecia":[]}`, 1},
		{"zmiana", dodanie(), 1},
	} {
		przed := b.odezwalaSie.Load()
		b.wyslij(krok.wiadomosc)
		// Karta czyta po kolei, więc ten błąd przychodzi dopiero po obsłużeniu poprzedniej wiadomości.
		b.wyslij("to nie JSON")
		for b.odbierz("blad").Powod != "to nie jest poprawny JSON" {
			continue
		}
		if ile := b.odezwalaSie.Load() - przed; ile != krok.uzycia {
			t.Errorf("%s: użyć %d, a miało być %d", krok.nazwa, ile, krok.uzycia)
		}
	}
}

// Zegar jest tu udawany, więc połączenie też musi być w pamięci.
func TestNieruszanaKartaDostajePulsTakzeGdyPingCzeka(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, przepustka := nowePokoje(t)
		var uzycia, pingi atomic.Int64
		serwer := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			polaczenie, err := Przyjmij(w, r)
			if err != nil {
				t.Error(err)
				return
			}
			p.Rozmawiaj(t.Context(), przepustka, polaczenie, sluchaczUzyc(func() { uzycia.Add(1) }))
		}))
		polaczenie, _, err := websocket.Dial(t.Context(), serwer.URL, &websocket.DialOptions{ //nolint:bodyclose // biblioteka zamyka treść sama
			HTTPClient: serwer.Client(),
			OnPingReceived: func(context.Context, []byte) bool {
				pingi.Add(1)
				return false // bez odpowiedzi
			},
		})
		sprawdz(t, err)
		defer func() {
			_ = polaczenie.CloseNow()
			time.Sleep(czasPustegoPokoju + time.Second) // test musi poczekać na koniec gorutyny pokoju
		}()

		for range 2 { // lista osób i nazwa tablicy
			_, _, err = polaczenie.Read(t.Context())
			sprawdz(t, err)
		}
		for range 3 { // ping wychodzi po 20 sekundach, więc trzeci puls przychodzi w trakcie czekania na odpowiedź
			przed := time.Now()
			_, dane, err := polaczenie.Read(t.Context())
			sprawdz(t, err)
			if minelo := time.Since(przed); string(dane) != `{"typ":"puls"}` || minelo != coIlePuls {
				t.Errorf("%s po %v, a miał być puls po %v", dane, minelo, coIlePuls)
			}
		}
		if pingi.Load() != 1 || uzycia.Load() != 0 {
			t.Errorf("pingów %d, a miał być 1; użyć %d, a miało nie być żadnego", pingi.Load(), uzycia.Load())
		}
	})
}
