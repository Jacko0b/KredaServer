// Wspólne pomocniki testów pokoju: pokoje na czystej bazie, kolejka karty, udawana przeglądarka i wiadomości, które wysyła.

package pokoj

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/coder/websocket"
	"golang.org/x/crypto/bcrypt"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

// nowePokoje zwraca pokoje na czystej bazie i przepustkę właściciela nowej tablicy.
func nowePokoje(t *testing.T) (*Pokoje, konta.Przepustka) {
	t.Helper()
	m, err := magazyn.Otworz(t.Context(), filepath.Join(t.TempDir(), "dane"))
	sprawdz(t, err)
	t.Cleanup(func() { sprawdz(t, m.Zamknij()) })
	return Nowe(m), nowaOsoba(t, m, "ola")
}

// nowaOsoba zakłada konto z własną tablicą i zwraca przepustkę na nią.
func nowaOsoba(t *testing.T, m *magazyn.Magazyn, nick string) konta.Przepustka {
	t.Helper()
	k := konta.Nowe(m)
	const haslo = "Zielona-tablica-7319"
	skrot, err := bcrypt.GenerateFromPassword([]byte(haslo), bcrypt.MinCost) // zwykły koszt trwałby sekundy
	sprawdz(t, err)
	sprawdz(t, m.DodajKonto(t.Context(), nick, nick, skrot))
	klucz, err := k.Zaloguj(t.Context(), nick, haslo, netip.Addr{})
	sprawdz(t, err)
	osoba, err := k.Rozpoznaj(t.Context(), klucz)
	sprawdz(t, err)
	tablica, err := k.UtworzTablice(t.Context(), osoba)
	sprawdz(t, err)
	przepustka, err := k.WydajPrzepustke(t.Context(), osoba, tablica)
	sprawdz(t, err)
	return przepustka
}

func sprawdz(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// nowaKolejkaTestowa zwraca też kontekst karty, który kończy się razem z jej rozłączeniem.
func nowaKolejkaTestowa(t *testing.T, p *poczekalnia, o *osoba) (*kolejka, context.Context) {
	t.Helper()
	ctx, przerwij := context.WithCancelCause(t.Context())
	t.Cleanup(func() { przerwij(nil) })
	return p.nowaKolejka(o, przerwij), ctx
}

func bajty(ile int) wiadomosc {
	return wiadomosc{dane: make([]byte, ile)}
}

// przegladarka to druga strona połączenia.
type przegladarka struct {
	t           *testing.T
	polaczenie  *websocket.Conn
	zabierz     context.CancelCauseFunc // zabiera prawo do tablicy, a z przyczyną udaje błąd serwera
	odezwalaSie *atomic.Int64           // ile razy pokój uznał, że osoba używa tablicy
	koniec      <-chan struct{}         // zamknięty, gdy Rozmawiaj wróci
}

// sluchaczUzyc to Sluchacz dla testów, które obchodzi tylko to, czy osoba się odezwała.
func sluchaczUzyc(odezwalaSie func()) Sluchacz {
	return Sluchacz{OdezwalaSie: odezwalaSie, Patrzy: func(int64, int64, float64, time.Time) {}, Konczy: func() {}}
}

func polacz(t *testing.T, p *Pokoje, przepustka konta.Przepustka) przegladarka {
	t.Helper()
	prawo, zabierz := context.WithCancelCause(t.Context())
	var odezwalaSie atomic.Int64
	koniec := make(chan struct{})
	serwer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(koniec)
		polaczenie, err := Przyjmij(w, r)
		if err != nil {
			t.Error(err)
			return
		}
		p.Rozmawiaj(prawo, przepustka, polaczenie, sluchaczUzyc(func() { odezwalaSie.Add(1) }))
	}))
	polaczenie, _, err := websocket.Dial(t.Context(), serwer.URL, nil) //nolint:bodyclose // biblioteka zamyka treść sama
	sprawdz(t, err)
	polaczenie.SetReadLimit(-1)
	t.Cleanup(func() {
		_ = polaczenie.CloseNow()
		<-koniec
		serwer.Close()
	})
	return przegladarka{t: t, polaczenie: polaczenie, zabierz: zabierz, odezwalaSie: &odezwalaSie, koniec: koniec}
}

func (b przegladarka) wyslij(wiadomosc string) {
	b.t.Helper()
	sprawdz(b.t, b.polaczenie.Write(b.t.Context(), websocket.MessageText, []byte(wiadomosc)))
}

type odebrana struct {
	Typ       string
	ID        string
	X, Y      int64
	Temu      int64
	Za        int64
	Wersja    int64
	Powod     string
	ZaDuza    bool
	Nazwa     string
	Osoby     []protokol.ObecnaKarta
	OdNowa    bool
	Dalej     bool
	Kolejnosc map[string]int64
	Elementy  []struct{ ID string }
	Zmiany    []struct {
		Operacja, ID string
		Element      struct {
			ID           string
			X            int64
			Kolejnosc    int64
			Przesuniecia [][]int64
		}
	}
}

// odbierz zwraca pierwszą wiadomość podanego typu i pomija wcześniejsze.
func (b przegladarka) odbierz(typ string) odebrana {
	b.t.Helper()
	ctx, anuluj := context.WithTimeout(b.t.Context(), 10*time.Second)
	defer anuluj()
	for {
		_, dane, err := b.polaczenie.Read(ctx)
		if err != nil {
			b.t.Fatalf("czekanie na %q: %v", typ, err)
		}
		var w odebrana
		sprawdz(b.t, json.Unmarshal(dane, &w))
		if w.Typ == typ {
			return w
		}
	}
}

// kodZamkniecia czyta, aż serwer zamknie połączenie.
func (b przegladarka) kodZamkniecia() websocket.StatusCode {
	b.t.Helper()
	ctx, anuluj := context.WithTimeout(b.t.Context(), 10*time.Second)
	defer anuluj()
	for {
		if _, _, err := b.polaczenie.Read(ctx); err != nil {
			return websocket.CloseStatus(err)
		}
	}
}

func dodanie() string {
	return listaKresek(uuid.NewV4(), 1, 5000, "")
}

func dodanaKreska(id uuid.UUID, x int64, przesuniecia string) string {
	return fmt.Sprintf(`{"operacja":"dodaj","element":{"id":%q,"rodzaj":"kreska","x":%d,"y":5000,`+
		`"przesuniecia":[%s],"kolor":"#000000","grubosc":40,"krycie":100}}`, id, x, przesuniecia)
}

func listaKresek(lista uuid.UUID, ile int, x int64, przesuniecia string) string {
	zmiany := make([]string, ile)
	for i := range zmiany {
		zmiany[i] = dodanaKreska(uuid.NewV4(), x, przesuniecia)
	}
	return fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[%s]}`, lista, strings.Join(zmiany, ","))
}

const patrzTu = `{"typ":"kawalki","kawalki":[{"x":0,"y":0,"wersja":0}]}`

// narysujDuzyKawalek dodaje do kawałka (0, 0) kreski po około 54 KB.
func narysujDuzyKawalek(b przegladarka, kresek int) {
	b.t.Helper()
	dlugaKreska := strings.TrimSuffix(strings.Repeat("[10,0,500],", 5000), ",")
	for range kresek {
		b.wyslij(listaKresek(uuid.NewV4(), 1, 0, dlugaKreska))
		b.odbierz("potwierdzenie")
	}
}
