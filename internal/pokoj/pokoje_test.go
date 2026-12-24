// Testy pokoju na prawdziwych połączeniach i bazie: zamykanie, kolejność wersji i ruch, który nie trafia do bazy.

package pokoj

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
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
	k := konta.Nowe(m)
	const haslo = "Zielona-tablica-7319"
	skrot, err := bcrypt.GenerateFromPassword([]byte(haslo), bcrypt.MinCost) // zwykły koszt trwałby sekundy
	sprawdz(t, err)
	sprawdz(t, m.DodajKonto(t.Context(), "ola", "ola", skrot))
	klucz, err := k.Zaloguj(t.Context(), "ola", haslo, netip.Addr{})
	sprawdz(t, err)
	ola, err := k.Rozpoznaj(t.Context(), klucz)
	sprawdz(t, err)
	tablica, err := k.UtworzTablice(t.Context(), ola)
	sprawdz(t, err)
	przepustka, err := k.WydajPrzepustke(t.Context(), ola, tablica)
	sprawdz(t, err)
	return Nowe(m), przepustka
}

func sprawdz(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// przegladarka to druga strona połączenia.
type przegladarka struct {
	t           *testing.T
	polaczenie  *websocket.Conn
	zabierz     context.CancelCauseFunc // zabiera prawo do tablicy, a z przyczyną udaje błąd serwera
	odezwalaSie *atomic.Int64           // ile razy pokój uznał, że osoba używa tablicy
	koniec      <-chan struct{}         // zamknięty, gdy Rozmawiaj wróci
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
		p.Rozmawiaj(prawo, przepustka, polaczenie, func() { odezwalaSie.Add(1) })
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
	Typ      string
	ID       string
	X, Y     int64
	Wersja   int64
	Powod    string
	Osoby    []protokol.ObecnaKarta
	OdNowa   bool
	Dalej    bool
	Elementy []struct{ ID string }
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

func dodanie(x int64) string {
	return listaKresek(uuid.NewV4(), 1, x, "")
}

func listaKresek(lista uuid.UUID, ile int, x int64, przesuniecia string) string {
	zmiany := make([]string, ile)
	for i := range zmiany {
		zmiany[i] = fmt.Sprintf(`{"operacja":"dodaj","element":{"id":%q,"rodzaj":"kreska","x":%d,"y":5000,`+
			`"przesuniecia":[%s],"kolor":"#000000","grubosc":40,"krycie":100}}`, uuid.NewV4(), x, przesuniecia)
	}
	return fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[%s]}`, lista, strings.Join(zmiany, ","))
}

const (
	patrzTu    = `{"typ":"kawalki","kawalki":[{"x":0,"y":0,"wersja":0}]}`
	patrzDalej = `{"typ":"kawalki","kawalki":[{"x":1,"y":0,"wersja":0}]}`
)

func TestKodZamknieciaMowiDlaczego(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	kursor := `{"typ":"kursor","x":0,"y":0}`
	for nazwa, przypadek := range map[string]struct {
		przepustka konta.Przepustka
		zrob       func(przegladarka)
		chce       websocket.StatusCode
	}{
		"pusta przepustka":       {konta.Przepustka{}, func(przegladarka) {}, websocket.StatusPolicyViolation},
		"utrata prawa":           {przepustka, func(b przegladarka) { b.zabierz(nil) }, websocket.StatusPolicyViolation},
		"błąd sprawdzania prawa": {przepustka, func(b przegladarka) { b.zabierz(errors.New("baza")) }, websocket.StatusInternalError},
		"za duża wiadomość": {przepustka, func(b przegladarka) {
			b.wyslij(`{"smiec":"` + strings.Repeat("a", protokol.MaksRozmiar) + `"}`)
		}, websocket.StatusMessageTooBig},
		"za dużo wiadomości": {przepustka, func(b przegladarka) {
			for range maksNaSekunde + 1 {
				b.wyslij(kursor)
			}
		}, websocket.StatusPolicyViolation},
	} {
		time.Sleep(oknoTempa) // to ta sama osoba, więc wiadomości z poprzedniego przypadku nadal się liczą
		b := polacz(t, p, przypadek.przepustka)
		przypadek.zrob(b)
		if kod := b.kodZamkniecia(); kod != przypadek.chce {
			t.Errorf("%s: kod %d, a miał być %d", nazwa, kod, przypadek.chce)
		}
	}

	ostatnia := polacz(t, p, przepustka)
	ostatnia.odbierz("osoby")
	go p.Zamknij(t.Context())
	if kod := ostatnia.kodZamkniecia(); kod != websocket.StatusGoingAway {
		t.Errorf("koniec pracy serwera: kod %d", kod)
	}
	if kod := polacz(t, p, przepustka).kodZamkniecia(); kod != websocket.StatusGoingAway {
		t.Errorf("wejście po końcu pracy: kod %d", kod)
	}
}

// Zaraz po wejściu serwer wysyła listę osób, więc prawo często kończy się w trakcie wysyłania.
func TestPowodZamknieciaDocieraMimoTrwajacegoWysylania(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	for nr := range 100 {
		b := polacz(t, p, przepustka)
		b.zabierz(nil)
		if kod := b.kodZamkniecia(); kod != websocket.StatusPolicyViolation {
			t.Fatalf("połączenie %d: kod %d, a miał być %d", nr, kod, websocket.StatusPolicyViolation)
		}
		<-b.koniec
	}
}

func TestMilczacaPrzegladarkaTraciPolaczenieWCiaguSekundy(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	b := polacz(t, p, przepustka)
	b.odbierz("osoby")
	b.zabierz(nil) // przeglądarka już nic nie czyta, więc nie odpowie na pożegnanie
	select {
	case <-b.koniec:
	case <-time.After(time.Second):
		t.Error("po sekundzie od utraty prawa rozmowa nadal trwa")
	}
}

func TestKartaDostajeWersjeWKolejnosci(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	const list = 40
	oglada := polacz(t, p, przepustka)
	oglada.wyslij(patrzTu)
	oglada.odbierz("kawalek")
	for range 3 {
		autor := polacz(t, p, przepustka)
		go func() {
			for range list {
				_ = autor.polaczenie.Write(t.Context(), websocket.MessageText, []byte(dodanie(5000)))
				time.Sleep(time.Second / 25) // trzech autorów to jedna osoba, więc razem mieszczą się w limicie
			}
		}()
	}

	var ostatnia int64
	for zmiany := 0; zmiany < 3*list; {
		_, dane, err := oglada.polaczenie.Read(t.Context())
		sprawdz(t, err)
		var w odebrana
		sprawdz(t, json.Unmarshal(dane, &w))
		switch w.Typ {
		case "zmiana":
			zmiany++
			if zmiany%10 == 0 {
				oglada.wyslij(patrzTu)
			}
		case "kawalek":
		default:
			continue
		}
		if w.Wersja < ostatnia {
			t.Fatalf("po wersji %d przyszła %q z wersją %d", ostatnia, w.Typ, w.Wersja)
		}
		ostatnia = w.Wersja
	}
}

func TestListaDocieraMimoRozlaczeniaAutora(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	oglada, autor := polacz(t, p, przepustka), polacz(t, p, przepustka)
	oglada.wyslij(patrzTu)
	oglada.odbierz("kawalek")
	autor.wyslij(dodanie(5000))
	sprawdz(t, autor.polaczenie.Close(websocket.StatusNormalClosure, ""))
	oglada.odbierz("zmiana")
}

func TestBladListyMaJejIdentyfikatorARozmowaTrwa(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	b := polacz(t, p, przepustka)
	lista := uuid.NewV4().String()
	for nazwa, zmiana := range map[string]string{"zły kształt": `{"operacja":"wymaz"}`, "brak elementu": `{"operacja":"usun","id":"` + lista + `"}`} {
		b.wyslij(`{"typ":"zmiana","id":"` + lista + `","zmiany":[` + zmiana + `]}`)
		if blad := b.odbierz("blad"); blad.ID != lista || blad.Powod == "" {
			t.Errorf("%s: %+v, a miał być powód i identyfikator %s", nazwa, blad, lista)
		}
	}
	b.wyslij(dodanie(5000))
	b.odbierz("potwierdzenie")
}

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

func TestKursorIWidok(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	autor := polacz(t, p, przepustka)
	autor.odbierz("osoby") // dopiero teraz autor na pewno jest na liście osób przed oglądającym
	oglada := polacz(t, p, przepustka)
	oglada.wyslij(patrzDalej)
	oglada.odbierz("kawalek")

	// Pierwszy kursor jest poza widokiem. Trzeci już z niego wyszedł, ale oglądający musi o tym wiedzieć.
	for _, x := range []int64{1, 10240, 2} {
		autor.wyslij(fmt.Sprintf(`{"typ":"kursor","x":%d,"y":0}`, x))
	}
	autor.wyslij(`{"typ":"widok","x":-7,"y":0,"szerokosc":300,"wysokosc":200}`)
	for _, x := range []int64{10240, 2} {
		if kursor := oglada.odbierz("kursor"); kursor.X != x {
			t.Errorf("kursor na x=%d, a miał być na %d", kursor.X, x)
		}
	}
	if widok := oglada.odbierz("widok"); widok.X != -7 {
		t.Errorf("widok %+v", widok)
	}

	osoby := polacz(t, p, przepustka).odbierz("osoby").Osoby
	if len(osoby) != 3 || osoby[0].Widok == nil || osoby[0].Widok.X != -7 || osoby[0].Nick != "ola" {
		t.Errorf("nowa karta dowiedziała się o osobach %+v", osoby)
	}
}

func TestPustyPokojZnikaPoMinucie(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, przepustka := nowePokoje(t)
		wejdz := func() *otwarty {
			pok, _, err := p.wejdz(przepustka)
			sprawdz(t, err)
			return pok
		}
		pierwszy := wejdz()
		p.wyjdz(przepustka, pierwszy)
		time.Sleep(czasPustegoPokoju - time.Second)
		if wejdz() != pierwszy {
			t.Error("pokój zniknął przed upływem minuty")
		}
		time.Sleep(2 * czasPustegoPokoju)
		synctest.Wait()
		if len(p.otwarte) != 1 {
			t.Error("zniknął pokój, w którym ktoś jest")
		}
		p.wyjdz(przepustka, pierwszy)
		time.Sleep(czasPustegoPokoju + time.Second)
		synctest.Wait()
		if len(p.otwarte) != 0 || len(p.osoby) != 0 {
			t.Errorf("po minucie zostało pokoi %d i osób %d", len(p.otwarte), len(p.osoby))
		}
	})
}

func TestNajwyzejDwadziesciaKartJednejOsoby(t *testing.T) {
	p, przepustka := nowePokoje(t)
	for range maksKart {
		if _, _, err := p.wejdz(przepustka); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := p.wejdz(przepustka); !errors.Is(err, errZaDuzoKart) {
		t.Errorf("karta ponad limit: %v", err)
	}
}

func TestLimitWiadomosciDzialaPoPowrocie(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, przepustka := nowePokoje(t)
		wejdz := func() (*otwarty, *osoba) {
			pok, o, err := p.wejdz(przepustka)
			sprawdz(t, err)
			return pok, o
		}
		pamietanych := func() int {
			p.blokada.Lock()
			defer p.blokada.Unlock()
			return len(p.osoby)
		}
		pok, o := wejdz()
		for range maksNaSekunde {
			o.tempo.wolno(time.Now())
		}
		p.wyjdz(przepustka, pok)
		// Drugie wyjście jest później, więc minutnik z pierwszego nie może jeszcze usunąć osoby.
		time.Sleep(oknoTempa / 2)
		pok, o = wejdz()
		if o.tempo.wolno(time.Now()) {
			t.Error("po szybkim powrocie limit zaczął się od nowa")
		}
		p.wyjdz(przepustka, pok)
		time.Sleep(oknoTempa * 3 / 4)
		synctest.Wait()
		if pamietanych() != 1 {
			t.Error("osoba zniknęła przed upływem okna limitu od ostatniego wyjścia")
		}
		time.Sleep(czasPustegoPokoju) // znika też pokój, bo jego gorutyna musi się skończyć razem z testem
		synctest.Wait()
		if pamietanych() != 0 {
			t.Error("osoba bez kart nie zniknęła")
		}
	})
}

func TestDuzyKawalekPrzychodziPorcjami(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	b := polacz(t, p, przepustka)
	b.odbierz("osoby")
	dlugaKreska := strings.TrimSuffix(strings.Repeat("[10,0,500],", 5000), ",")
	const ile = 12 // około 650 KB
	for range ile {
		b.wyslij(listaKresek(uuid.NewV4(), 1, 0, dlugaKreska))
		b.odbierz("potwierdzenie")
	}
	b.wyslij(patrzTu)
	elementow := 0
	for nr := 1; ; nr++ {
		porcja := b.odbierz("kawalek")
		elementow += len(porcja.Elementy)
		if porcja.OdNowa != (nr == 1) || len(porcja.Elementy) > 10 {
			t.Errorf("porcja %d: odNowa=%t, elementów %d", nr, porcja.OdNowa, len(porcja.Elementy))
		}
		if !porcja.Dalej {
			break
		}
	}
	if elementow != ile {
		t.Errorf("porcje mają razem %d elementów, a miało być %d", elementow, ile)
	}
}

func TestNieodbierajaceKartyZajmujaNajwyzejSwojeMiejsca(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	pok, o, err := p.wejdz(przepustka)
	sprawdz(t, err)
	defer p.wyjdz(przepustka, pok)
	ctx, przerwij := context.WithCancelCause(t.Context())
	var grupa sync.WaitGroup
	defer grupa.Wait()
	defer przerwij(nil)
	// Kart nie obsługuje żadna gorutyna wysyłająca, więc żadna porcja nie zostanie odebrana.
	karty := make([]*karta, maksKart)
	for i := range karty {
		k := nowaKarta(ctx, przerwij, nil, pok.pokoj, o)
		karty[i] = k
		grupa.Go(k.wczytuj)
		pok.zlec(func() { pok.pokazuj(k, protokol.Kawalki{Kawalki: []protokol.Kawalek{{}}}) })
	}
	czekajacych := func() (ile int) {
		for _, k := range karty {
			if _, jest := k.kolejka.podejrzyj(); jest {
				ile++
			}
		}
		return ile
	}
	for koniec := time.Now().Add(5 * time.Second); czekajacych() < maksPorcjiOsoby && time.Now().Before(koniec); {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // tyle wystarczyłoby pozostałym kartom na odczyt pustego kawałka
	if ile := czekajacych(); ile != maksPorcjiOsoby || len(p.porcje) != maksPorcjiOsoby {
		t.Errorf("czeka %d porcji i zajmuje %d miejsc, a miało być po %d", ile, len(p.porcje), maksPorcjiOsoby)
	}
}

// Karta może zniknąć w dowolnej chwili między prośbą a odpowiedzią, więc test powtarza to wiele razy.
func TestZnikajaceKartyNieZatrzymujaPokoju(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	zostaje := polacz(t, p, przepustka)
	const (
		rownolegle = 10
		powtorzen  = 300
	)
	var grupa sync.WaitGroup
	for range rownolegle {
		grupa.Go(func() {
			for range powtorzen {
				pok, o, err := p.wejdz(przepustka)
				if err != nil {
					t.Error(err)
					return
				}
				ctx, przerwij := context.WithCancelCause(t.Context())
				k := nowaKarta(ctx, przerwij, nil, pok.pokoj, o)
				var wczytywanie sync.WaitGroup
				wczytywanie.Go(k.wczytuj)
				for range 6 {
					pok.zlec(func() { pok.pokazuj(k, protokol.Kawalki{}) })
				}
				przerwij(nil)
				wczytywanie.Wait()
				p.wyjdz(przepustka, pok)
			}
		})
	}
	grupa.Wait()
	zostaje.wyslij(dodanie(5000))
	zostaje.odbierz("potwierdzenie")
}

func TestZamkniecieNieCzekaDluzejNizTermin(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	// Każda kreska przechodzi przez 60 kawałków, więc lista jest blisko limitu wpisów.
	const kresek = 68
	karty := make([]przegladarka, maksKart)
	for i := range karty {
		karty[i] = polacz(t, p, przepustka)
		karty[i].odbierz("osoby")
	}
	for _, b := range karty {
		b.wyslij(listaKresek(uuid.NewV4(), kresek, 0, "["+fmt.Sprint(59*10240)+",0]"))
	}
	p.blokada.Lock()
	o := p.osoby[przepustka.Konto()]
	p.blokada.Unlock()
	odebranych := func() int {
		o.tempo.blokada.Lock()
		defer o.tempo.blokada.Unlock()
		return o.tempo.nastepna
	}
	for odebranych() < len(karty) {
		time.Sleep(time.Millisecond)
	}

	const termin = 100 * time.Millisecond
	ctx, anuluj := context.WithTimeout(t.Context(), termin)
	defer anuluj()
	start := time.Now()
	p.Zamknij(ctx)
	if trwalo := time.Since(start); trwalo > termin+2*time.Second { // z zapasem na obciążony komputer
		t.Errorf("zamykanie trwało %v", trwalo)
	}
	if err := p.zapisy.Err(); err == nil {
		t.Error("wszystkie listy zdążyły się zapisać, więc test niczego nie sprawdził")
	}
}
