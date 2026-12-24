// Testy końca prawa do otwartej tablicy: wylogowanie działa od razu, a zmiana hasła w osobnej komendzie po chwili.

package konta

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func dopokiMaPrawo(t *testing.T, k *Konta, p Przepustka) context.Context {
	t.Helper()
	ctx, wyszedl, err := k.DopokiMaPrawo(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(wyszedl)
	return ctx
}

func TestWylogowanieKonczyKontekstyTylkoTejSesji(t *testing.T) {
	k := noweKonta(t)
	wlasciciel, czlonek := tablicaZCzlonkiem(t, k)
	ctxWlasciciela, ctxCzlonka := dopokiMaPrawo(t, k, wlasciciel), dopokiMaPrawo(t, k, czlonek)

	if err := k.Wyloguj(t.Context(), czlonek.osoba); err != nil {
		t.Fatal(err)
	}
	if ctxCzlonka.Err() == nil || ctxWlasciciela.Err() != nil {
		t.Errorf("po wylogowaniu członka: członek %v, właściciel %v", ctxCzlonka.Err(), ctxWlasciciela.Err())
	}
	if _, _, err := k.DopokiMaPrawo(t.Context(), czlonek); !errors.Is(err, ErrBrakSesji) {
		t.Errorf("przepustka sprzed wylogowania: %v", err)
	}
}

func TestZmianaHaslaPozaSerweremKonczyKontekst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := noweKonta(t)
		wlasciciel, czlonek := tablicaZCzlonkiem(t, k)
		ctxWlasciciela, ctxCzlonka := dopokiMaPrawo(t, k, wlasciciel), dopokiMaPrawo(t, k, czlonek)

		// Komenda "kreda haslo" to inny proces, więc zmienia tylko bazę.
		if err := k.magazyn.ZmienHaslo(t.Context(), czlonek.Nick(), []byte("nowy skrót")); err != nil {
			t.Fatal(err)
		}
		time.Sleep(coIleSprawdzac + time.Second)
		if ctxCzlonka.Err() == nil || ctxWlasciciela.Err() != nil {
			t.Errorf("po zmianie hasła członka: członek %v, właściciel %v", ctxCzlonka.Err(), ctxWlasciciela.Err())
		}
	})
}
