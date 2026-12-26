// Testy karty: kiedy uznaje, że osoba używa tablicy, i jak daje przeglądarce znać, że połączenie działa.

package pokoj

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"
)

func TestUzyciemJestWiadomoscANieSamoPolaczenie(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	b := polacz(t, p, przepustka)
	b.odbierz("osoby")
	if ile := b.odezwalaSie.Load(); ile != 0 {
		t.Errorf("przed pierwszą wiadomością: %d użyć", ile)
	}
	b.wyslij(patrzTu)
	b.odbierz("kawalek")
	if ile := b.odezwalaSie.Load(); ile != 1 {
		t.Errorf("po jednej wiadomości: %d użyć", ile)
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
			p.Rozmawiaj(t.Context(), przepustka, polaczenie, func() { uzycia.Add(1) })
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
