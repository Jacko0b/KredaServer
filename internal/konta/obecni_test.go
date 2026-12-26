// Testy końca prawa do otwartej tablicy: wylogowanie działa od razu, a zmiana hasła w osobnej komendzie,
// wygaśnięcie sesji i błąd bazy po chwili.

package konta

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

func dopokiMaPrawo(t *testing.T, k *Konta, p Przepustka) (context.Context, *Obecnosc) {
	t.Helper()
	ctx, obecnosc, err := k.DopokiMaPrawo(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(obecnosc.Wyszla)
	return ctx, obecnosc
}

func TestWylogowanieKonczyKontekstyTylkoTejSesji(t *testing.T) {
	k := noweKonta(t)
	wlasciciel, czlonek := tablicaZCzlonkiem(t, k)
	ctxWlasciciela, _ := dopokiMaPrawo(t, k, wlasciciel)
	ctxCzlonka, _ := dopokiMaPrawo(t, k, czlonek)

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
		ctxWlasciciela, _ := dopokiMaPrawo(t, k, wlasciciel)
		ctxCzlonka, _ := dopokiMaPrawo(t, k, czlonek)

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

func TestSesjaWygasaTylkoBezczynnejKarcie(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := noweKonta(t)
		wlasciciel, czlonek := tablicaZCzlonkiem(t, k)
		ctxCzynnej, czynna := dopokiMaPrawo(t, k, wlasciciel)
		ctxBezczynnej, _ := dopokiMaPrawo(t, k, czlonek)

		// Obie sesje były ostatnio używane tak dawno, że zaraz wygasną.
		zostalo := 2 * coIleSprawdzac
		for _, p := range []Przepustka{wlasciciel, czlonek} {
			if err := k.magazyn.OdnotujUzycie(t.Context(), p.osoba.sesja, time.Now().Add(zostalo-waznoscSesji)); err != nil {
				t.Fatal(err)
			}
		}
		czynna.OdezwalaSie()
		time.Sleep(coIleSprawdzac + time.Second)
		if ctxBezczynnej.Err() != nil {
			t.Error("sesja bezczynnej karty skończyła się przed czasem")
		}
		time.Sleep(zostalo)
		if przyczyna := context.Cause(ctxBezczynnej); !errors.Is(przyczyna, context.Canceled) {
			t.Errorf("bezczynna karta po czasie ważności sesji: przyczyna %v", przyczyna)
		}
		if ctxCzynnej.Err() != nil {
			t.Error("karta, która się odezwała, straciła sesję")
		}
	})
}

func TestBladBazyKonczyKontekstZInnaPrzyczyna(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, err := magazyn.Otworz(t.Context(), filepath.Join(t.TempDir(), "dane"))
		if err != nil {
			t.Fatal(err)
		}
		k := Nowe(m)
		wlasciciel, _ := tablicaZCzlonkiem(t, k)
		ctx, _ := dopokiMaPrawo(t, k, wlasciciel)

		if err := m.Zamknij(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(coIleSprawdzac + time.Second)
		if przyczyna := context.Cause(ctx); przyczyna == nil || errors.Is(przyczyna, context.Canceled) {
			t.Errorf("po błędzie bazy przyczyna %v wygląda jak trwające prawo albo jego utrata", przyczyna)
		}
	})
}

func TestPierwszeDzialanieZapisujeWizyteOdRazu(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := noweKonta(t)
		wlasciciel, _ := tablicaZCzlonkiem(t, k)
		_, obecnosc := dopokiMaPrawo(t, k, wlasciciel)
		uzyto := func() time.Time {
			t.Helper()
			synctest.Wait()
			tablice, err := k.MojeTablice(t.Context(), wlasciciel.osoba)
			if err != nil {
				t.Fatal(err)
			}
			return tablice[0].Uzyto
		}
		if !uzyto().IsZero() {
			t.Fatal("samo otwarcie tablicy zapisało wizytę")
		}

		pierwsze := time.Now()
		obecnosc.OdezwalaSie()
		if got := uzyto(); !got.Equal(pierwsze) {
			t.Errorf("po pierwszym działaniu użyto %v, a działanie było %v", got, pierwsze)
		}

		time.Sleep(time.Second)
		nastepne := time.Now()
		obecnosc.OdezwalaSie()
		if got := uzyto(); !got.Equal(pierwsze) {
			t.Errorf("następne działanie zapisało się od razu: %v", got)
		}
		time.Sleep(coIleSprawdzac)
		if got := uzyto(); !got.Equal(nastepne) {
			t.Errorf("po sprawdzeniu użyto %v, a ma być chwila działania %v", got, nastepne)
		}
	})
}
