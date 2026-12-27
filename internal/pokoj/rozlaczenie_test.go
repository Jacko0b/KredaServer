// Testy zamykania połączenia przez serwer: jakim kodem, czy powód dociera i jak szybko.

package pokoj

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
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

func TestNadmiarOdrzuconychKartNieCzekaNaPozegnanie(t *testing.T) {
	t.Parallel()
	p, przepustka := nowePokoje(t)
	for range maksPozegnanOdmow {
		p.odmowy <- struct{}{} // tyle odrzuconych kart jeszcze nie odpowiedziało
	}
	odrzucona := polacz(t, p, konta.Przepustka{})
	select {
	case <-odrzucona.koniec: // przeglądarka nic nie czyta, więc na pożegnanie by nie odpowiedziała
	case <-time.After(czasPozegnania / 2):
		t.Error("karta ponad limit pożegnań nadal zajmuje połączenie")
	}
	if kod := odrzucona.kodZamkniecia(); kod != -1 {
		t.Errorf("karta ponad limit pożegnań: kod %d", kod)
	}

	wpuszczona := polacz(t, p, przepustka)
	wpuszczona.odbierz("osoby")
	wpuszczona.zabierz(nil)
	if kod := wpuszczona.kodZamkniecia(); kod != websocket.StatusPolicyViolation {
		t.Errorf("wpuszczona karta przy pełnym limicie odmów: kod %d", kod)
	}

	p.odmowy.zwolnij()
	if kod := polacz(t, p, konta.Przepustka{}).kodZamkniecia(); kod != websocket.StatusPolicyViolation {
		t.Errorf("odrzucona karta, dla której jest miejsce: kod %d", kod)
	}
}
