// Testy wchodzenia do pokoju i wychodzenia z niego, limitów jednej osoby i zamykania serwera.

package pokoj

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"
	"uuid"
)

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
