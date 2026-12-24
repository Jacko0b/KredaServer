// Testy zakładania kont z zaproszenia: kiedy liczy się skrót hasła, kto zajmuje miejsce i że logowanie na to nie czeka.
// Skrót widać po kanale miejsc: test sam zajmuje miejsca albo oddaje je w wybranej chwili.

package konta

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"testing"
	"testing/synctest"
)

const hasloTestowe = "Zielona-tablica-7319"

// zaproszenieTestowe zwraca przepustkę właściciela tablicy i klucz zaproszenia na nią.
func zaproszenieTestowe(t *testing.T, k *Konta, miejsca int) (wlasciciel Przepustka, klucz string) {
	t.Helper()
	ola := osobaTestowa(t, k, "ola")
	tablica, err := k.UtworzTablice(t.Context(), ola)
	if err != nil {
		t.Fatal(err)
	}
	wlasciciel = przepustka(t, k, ola, tablica)
	_, klucz, err = k.Zapros(t.Context(), wlasciciel, miejsca)
	if err != nil {
		t.Fatal(err)
	}
	return wlasciciel, klucz
}

// zakladajNaraz zaczyna tyle prób z różnymi nickami i zwraca kanał, na który trafi wynik każdej.
func zakladajNaraz(ctx context.Context, k *Konta, klucz string, ile int) <-chan error {
	wyniki := make(chan error, ile)
	for i := range ile {
		go func() {
			_, _, err := k.ZalozKontoZZaproszenia(ctx, klucz, fmt.Sprintf("gosc-%d", i), hasloTestowe)
			wyniki <- err
		}()
	}
	return wyniki
}

func sprawdzLiczbeOsob(t *testing.T, k *Konta, wlasciciel Przepustka, chce int) {
	t.Helper()
	osoby, err := k.Czlonkowie(t.Context(), wlasciciel)
	if err != nil {
		t.Fatal(err)
	}
	if len(osoby) != chce {
		t.Errorf("na tablicy jest %d osób, a miało być %d", len(osoby), chce)
	}
}

func TestOdmowaNieCzekaNaSkrot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := noweKonta(t)
		_, klucz := zaproszenieTestowe(t, k, 1)
		k.hasla.miejsca = nil // na takim kanale liczenie skrótu czekałoby bez końca
		for _, proba := range []struct {
			klucz, nick string
			chce        error
		}{
			{klucz, "Ola", errZajetyNick},
			{"zmyślony", "Ola", ErrZaproszenie},
			{"zmyślony", "zły nick", ErrZaproszenie},
		} {
			if _, _, err := k.ZalozKontoZZaproszenia(t.Context(), proba.klucz, proba.nick, hasloTestowe); !errors.Is(err, proba.chce) {
				t.Errorf("%s, %s: błąd %v, a miał być %v", proba.klucz, proba.nick, err, proba.chce)
			}
		}
	})
}

func TestJednoMiejsceToJedenSkrotIJednoKonto(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const proby = 5
		k := noweKonta(t)
		wlasciciel, klucz := zaproszenieTestowe(t, k, 1)
		k.hasla.miejsca = make(miejsca) // bez bufora: każdy skrót wymaga zgody testu
		wyniki := zakladajNaraz(t.Context(), k, klucz, proby)

		<-k.hasla.miejsca
		k.hasla.miejsca <- struct{}{} // tylko jeden skrót, następny zawiesiłby test

		zalozone := 0
		for range proby {
			switch err := <-wyniki; {
			case err == nil:
				zalozone++
			case !errors.Is(err, ErrZaproszenie):
				t.Errorf("błąd %v, a miał być %v", err, ErrZaproszenie)
			}
		}
		if zalozone != 1 {
			t.Errorf("powstało %d kont, a miało 1", zalozone)
		}
		sprawdzLiczbeOsob(t, k, wlasciciel, 2)
	})
}

func TestLogowanieNieCzekaNaZakladanieKont(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const proby = 5
		k := noweKonta(t)
		wlasciciel, klucz := zaproszenieTestowe(t, k, proby)
		if err := k.ZalozKonto(t.Context(), "kuba", hasloTestowe); err != nil {
			t.Fatal(err)
		}
		// Ktoś właśnie zakłada konto i liczy skrót, a za nim stoją następni.
		k.zakladanie <- struct{}{}
		k.hasla.miejsca <- struct{}{}
		ctx, rozlacz := context.WithCancel(t.Context())
		wyniki := zakladajNaraz(ctx, k, klucz, proby)
		synctest.Wait()

		if _, err := k.Zaloguj(t.Context(), "kuba", hasloTestowe, netip.MustParseAddr("192.0.2.1")); err != nil {
			t.Errorf("logowanie: %v", err)
		}
		rozlacz()
		for range proby {
			if err := <-wyniki; !errors.Is(err, context.Canceled) {
				t.Errorf("rozłączenie w kolejce: %v", err)
			}
		}
		sprawdzLiczbeOsob(t, k, wlasciciel, 1)
	})
}

func TestRozlaczenieWTrakcieSkrotuZajmujeMiejsce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		k := noweKonta(t)
		wlasciciel, klucz := zaproszenieTestowe(t, k, 1)
		k.hasla.miejsca = make(miejsca)
		ctx, rozlacz := context.WithCancel(t.Context())
		wyniki := zakladajNaraz(ctx, k, klucz, 1)

		<-k.hasla.miejsca // skrót zaczyna się liczyć
		rozlacz()
		k.hasla.miejsca <- struct{}{} // i może się skończyć

		if err := <-wyniki; err != nil {
			t.Errorf("zakładanie konta: %v", err)
		}
		sprawdzLiczbeOsob(t, k, wlasciciel, 2)
		if zaproszenia, err := k.Zaproszenia(t.Context(), wlasciciel); err != nil || len(zaproszenia) != 0 {
			t.Errorf("czynne zaproszenia: %v (%v), a miało nie być żadnego", zaproszenia, err)
		}
	})
}
