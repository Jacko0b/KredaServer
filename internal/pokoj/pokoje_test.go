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
	Typ       string
	ID        string
	X, Y      int64
	Wersja    int64
	Powod     string
	Osoby     []protokol.ObecnaKarta
	OdNowa    bool
	Dalej     bool
	Kolejnosc map[string]int64
	Elementy  []struct{ ID string }
	Zmiany    []struct {
		Operacja, ID string
		Element      struct {
			ID           string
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
				_ = autor.polaczenie.Write(t.Context(), websocket.MessageText, []byte(dodanie()))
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
	autor.wyslij(dodanie())
	sprawdz(t, autor.polaczenie.Close(websocket.StatusNormalClosure, ""))
	oglada.odbierz("zmiana")
}

func TestBladListyMaJejIdentyfikatorARozmowaTrwa(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	b := polacz(t, p, przepustka)
	lista := uuid.NewV4().String()
	for nazwa, zmiana := range map[string]string{"zły kształt": `{"operacja":"wymaz"}`, "brak elementu": strings.Replace(dodanaKreska(uuid.NewV4(), 5000, ""), "dodaj", "zmien", 1)} {
		b.wyslij(`{"typ":"zmiana","id":"` + lista + `","zmiany":[` + zmiana + `]}`)
		if blad := b.odbierz("blad"); blad.ID != lista || blad.Powod == "" {
			t.Errorf("%s: %+v, a miał być powód i identyfikator %s", nazwa, blad, lista)
		}
	}
	b.wyslij(dodanie())
	b.odbierz("potwierdzenie")
}

func TestPoUsunieciuBrakujacegoElementuInniDostajaWlasciweZmiany(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	autor, oglada := polacz(t, p, przepustka), polacz(t, p, przepustka)
	oglada.wyslij(patrzTu)
	oglada.odbierz("kawalek")
	lista := func(zmiany ...string) string {
		return fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[%s]}`, uuid.NewV4(), strings.Join(zmiany, ","))
	}
	usuniecie := func(id uuid.UUID) string { return fmt.Sprintf(`{"operacja":"usun","id":%q}`, id) }
	jest := uuid.NewV4()
	autor.wyslij(lista(dodanaKreska(jest, 5000, "")))
	oglada.odbierz("zmiana")

	autor.wyslij(lista(usuniecie(uuid.NewV4()), usuniecie(jest)))

	zmiany := oglada.odbierz("zmiana").Zmiany
	if len(zmiany) != 1 || zmiany[0].Operacja != "usun" || zmiany[0].ID != jest.String() {
		t.Errorf("zmiany %+v, a miało być samo usunięcie %s", zmiany, jest)
	}
}

func przywrocenia(ids ...uuid.UUID) string {
	zmiany := make([]string, len(ids))
	for i, id := range ids {
		zmiany[i] = fmt.Sprintf(`{"operacja":"dodaj","id":%q}`, id)
	}
	return fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[%s]}`, uuid.NewV4(), strings.Join(zmiany, ","))
}

func TestPrzywroconyElementInniDostajaWCalosci(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	autor, oglada := polacz(t, p, przepustka), polacz(t, p, przepustka)
	oglada.wyslij(patrzTu)
	oglada.odbierz("kawalek")
	id, brak := uuid.NewV4(), uuid.NewV4()
	autor.wyslij(fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[%s]}`, uuid.NewV4(), dodanaKreska(id, 5000, "[7,8]")))
	autor.wyslij(fmt.Sprintf(`{"typ":"zmiana","id":%q,"zmiany":[{"operacja":"usun","id":%q}]}`, uuid.NewV4(), id))
	autor.odbierz("potwierdzenie")
	if kolejnosc := autor.odbierz("potwierdzenie").Kolejnosc; kolejnosc == nil || len(kolejnosc) != 0 {
		t.Errorf("po usunięciu kolejność to %v, a miała być pusta: jej brak oznacza powtórzoną listę", kolejnosc)
	}
	oglada.odbierz("zmiana")
	oglada.odbierz("zmiana")

	powrot := przywrocenia(brak, id)
	autor.wyslij(powrot)
	if kolejnosc := autor.odbierz("potwierdzenie").Kolejnosc; len(kolejnosc) != 1 || kolejnosc[id.String()] != 1 {
		t.Errorf("po przywróceniu kolejność to %v, a miała podać tylko %s na miejscu 1", kolejnosc, id)
	}
	zmiany := oglada.odbierz("zmiana").Zmiany
	if len(zmiany) != 1 || zmiany[0].Operacja != "dodaj" || zmiany[0].Element.ID != id.String() ||
		zmiany[0].Element.Kolejnosc != 1 || fmt.Sprint(zmiany[0].Element.Przesuniecia) != "[[7 8]]" {
		t.Errorf("zmiany %+v, a miała być cała kreska %s", zmiany, id)
	}
	autor.wyslij(powrot)
	if kolejnosc := autor.odbierz("potwierdzenie").Kolejnosc; kolejnosc != nil {
		t.Errorf("powtórzona lista ma kolejność %v, a miała jej nie mieć", kolejnosc)
	}
}

func TestDuzePrzywrocenieDocieraPoPowrocieKarty(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	autor, oglada := polacz(t, p, przepustka), polacz(t, p, przepustka)
	const ile = 25 // po około 54 KB, więc razem ponad limit karty
	narysujDuzyKawalek(autor, ile)
	autor.wyslij(patrzTu)
	var ids []uuid.UUID
	for dalej := true; dalej; {
		porcja := autor.odbierz("kawalek")
		for _, e := range porcja.Elementy {
			ids = append(ids, uuid.MustParse(e.ID))
		}
		dalej = porcja.Dalej
	}
	autor.wyslij(strings.ReplaceAll(przywrocenia(ids...), "dodaj", "usun"))
	usuniete := autor.odbierz("potwierdzenie").Wersja
	oglada.wyslij(patrzTu)
	oglada.odbierz("kawalek")

	autor.wyslij(przywrocenia(ids...))
	if kolejnosc := autor.odbierz("potwierdzenie").Kolejnosc; len(kolejnosc) != ile {
		t.Errorf("wróciło %d kresek, a miało %d", len(kolejnosc), ile)
	}
	if kod := oglada.kodZamkniecia(); kod != websocket.StatusTryAgainLater {
		t.Errorf("kod zamknięcia %d, a miał być %d", kod, websocket.StatusTryAgainLater)
	}
	wraca := polacz(t, p, przepustka)
	wraca.wyslij(fmt.Sprintf(`{"typ":"kawalki","kawalki":[{"x":0,"y":0,"wersja":%d}]}`, usuniete))
	elementow := 0
	for dalej := true; dalej; {
		porcja := wraca.odbierz("kawalek")
		elementow += len(porcja.Elementy)
		dalej = porcja.Dalej
	}
	if elementow != ile {
		t.Errorf("po powrocie karta dostała %d kresek, a miała %d", elementow, ile)
	}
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

		_, _, err = polaczenie.Read(t.Context()) // lista osób
		sprawdz(t, err)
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

// narysujDuzyKawalek dodaje do kawałka (0, 0) kreski po około 54 KB.
func narysujDuzyKawalek(b przegladarka, kresek int) {
	b.t.Helper()
	dlugaKreska := strings.TrimSuffix(strings.Repeat("[10,0,500],", 5000), ",")
	for range kresek {
		b.wyslij(listaKresek(uuid.NewV4(), 1, 0, dlugaKreska))
		b.odbierz("potwierdzenie")
	}
}

func TestDuzyKawalekPrzychodziPorcjami(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	b := polacz(t, p, przepustka)
	const ile = 12 // około 650 KB
	narysujDuzyKawalek(b, ile)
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

// nieodbierajaceKarty wchodzą do pokoju jako jedna nowa osoba i proszą o kawałek. Wysyłanie do nich trwa, dopóki test
// nie wywoła skonczWysylanie.
func nieodbierajaceKarty(t *testing.T, pok *pokoj, ile int) (o *osoba, rozlacz, skonczWysylanie func()) {
	t.Helper()
	o = &osoba{porcje: make(miejsca, maksPorcjiOsoby)}
	ctx, przerwij := context.WithCancelCause(t.Context())
	koniec := make(chan struct{})
	var grupa sync.WaitGroup
	for range ile {
		k := nowaKarta(ctx, przerwij, nil, pok, o)
		grupa.Go(k.wczytuj)
		grupa.Go(func() {
			<-koniec
			close(k.koniecWysylania)
		})
		pok.zlec(func() { pok.pokazuj(k, protokol.Kawalki{Kawalki: []protokol.Kawalek{{}}}) })
	}
	rozlacz = func() { przerwij(nil) }
	skonczWysylanie = sync.OnceFunc(func() { close(koniec) })
	t.Cleanup(func() {
		rozlacz()
		skonczWysylanie()
		grupa.Wait()
	})
	return o, rozlacz, skonczWysylanie
}

// czekajacychPorcji liczy kolejki, w których coś czeka. Karty z nieodbierajaceKarty dostają tylko porcje.
func czekajacychPorcji(p *poczekalnia, o *osoba) (ile int) {
	p.blokada.Lock()
	defer p.blokada.Unlock()
	for q := range p.kolejki {
		if q.osoba == o && q.czeka > 0 {
			ile++
		}
	}
	return ile
}

func czekajNa(t *testing.T, co string, prawda func() bool) {
	t.Helper()
	for koniec := time.Now().Add(10 * time.Second); !prawda(); time.Sleep(time.Millisecond) {
		if time.Now().After(koniec) {
			t.Fatalf("nie doczekał się: %s", co)
		}
	}
}

func TestNieodbierajaceKartyZajmujaTylkoMiejscaSwojejOsoby(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	pok, _, err := p.wejdz(przepustka)
	sprawdz(t, err)
	defer p.wyjdz(przepustka, pok)
	o, rozlacz, skonczWysylanie := nieodbierajaceKarty(t, pok.pokoj, maksKart)

	czekajNa(t, "wszystkie miejsca osoby zajęte", func() bool { return czekajacychPorcji(p.poczekalnia, o) == maksPorcjiOsoby })
	time.Sleep(50 * time.Millisecond) // tyle wystarczyłoby pozostałym kartom na odczyt pustego kawałka
	if ile := czekajacychPorcji(p.poczekalnia, o); ile != maksPorcjiOsoby || len(p.porcje) != 0 {
		t.Errorf("czeka %d porcji i zajmują %d wspólnych miejsc, a miało być %d i 0", ile, len(p.porcje), maksPorcjiOsoby)
	}

	rozlacz()
	time.Sleep(50 * time.Millisecond)
	if ile := len(o.porcje); ile != maksPorcjiOsoby {
		t.Errorf("po rozłączeniu, a przed końcem wysyłania zajętych jest %d miejsc osoby, a miało być %d", ile, maksPorcjiOsoby)
	}
	skonczWysylanie()
	czekajNa(t, "wolne miejsca osoby po końcu wysyłania", func() bool { return len(o.porcje) == 0 })
}

func TestNieodbierajaceOsobyNieWstrzymujaKawalkowInnejTablicy(t *testing.T) {
	t.Parallel()
	p, ola := nowePokoje(t)
	kuba := nowaOsoba(t, p.magazyn, "kuba")
	inna := polacz(t, p, kuba)
	const kresek = 12
	narysujDuzyKawalek(inna, kresek)

	pok, _, err := p.wejdz(ola)
	sprawdz(t, err)
	defer p.wyjdz(ola, pok)
	for range maksPorcji + 1 {
		o, _, _ := nieodbierajaceKarty(t, pok.pokoj, 2)
		czekajNa(t, "obie karty osoby mają porcję", func() bool { return czekajacychPorcji(p.poczekalnia, o) == 2 })
	}
	inna.wyslij(patrzTu)
	elementow := 0
	for dalej := true; dalej; {
		porcja := inna.odbierz("kawalek")
		elementow += len(porcja.Elementy)
		dalej = porcja.Dalej
	}
	if elementow != kresek {
		t.Errorf("kawałek ma %d elementów, a miał mieć %d", elementow, kresek)
	}
}

func TestKartyCzekajaceNaZajetyPokojNieTrzymajaWspolnychMiejsc(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	pok, _, err := p.wejdz(przepustka)
	sprawdz(t, err)
	defer p.wyjdz(przepustka, pok)
	wolny := make(chan struct{})
	pok.zlec(func() { <-wolny })

	ctx, przerwij := context.WithCancelCause(t.Context())
	var grupa sync.WaitGroup
	for range maksPorcji {
		k := nowaKarta(ctx, przerwij, nil, pok.pokoj, &osoba{porcje: make(miejsca, maksPorcjiOsoby)})
		grupa.Go(k.wczytuj)
		k.poprosOPorcje()
		czekajNa(t, "karta zajmuje miejsce swojej osoby", func() bool { return len(k.osoba.porcje) == 1 })
	}
	time.Sleep(50 * time.Millisecond) // tyle wystarczyłoby na zajęcie wspólnych miejsc
	if ile := len(p.porcje); ile != 0 {
		t.Errorf("zajętych jest %d wspólnych miejsc, choć nic nie jest czytane", ile)
	}
	close(wolny)
	przerwij(nil)
	grupa.Wait()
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
				wczytywanie.Go(k.wysylaj)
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
	zostaje.wyslij(dodanie())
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
