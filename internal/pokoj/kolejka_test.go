// Testy limitów jednej karty: co przepada, co rozłącza, ile zajmuje miejsca i ile wiadomości wolno wysłać.

package pokoj

import (
	"context"
	"errors"
	"testing"
	"time"
)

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

func TestNajpierwPrzepadaRuchNaZywo(t *testing.T) {
	q, ctx := nowaKolejkaTestowa(t, nowaPoczekalnia(), &osoba{})
	q.dodajNaZywo([]byte("mieści się"))
	q.dodaj(bajty(maksNaZywo))
	q.dodajNaZywo([]byte("przepada"))
	if ile := len(q.wiadomosci); ile != 2 {
		t.Fatalf("w kolejce jest %d wiadomości, a miał być jeden ruch i zmiana", ile)
	}
	q.dodaj(bajty(maksKarty - q.czeka))
	if ctx.Err() != nil {
		t.Fatal("zmiana, która mieści się co do bajtu, rozłączyła kartę")
	}
	q.dodaj(bajty(1))
	if !errors.Is(context.Cause(ctx), errNieOdbiera) {
		t.Errorf("zmiana ponad limit: przyczyna rozłączenia %v", context.Cause(ctx))
	}
}

func TestWiadomoscZajmujeMiejsceDoKoncaWysylania(t *testing.T) {
	p, o := nowaPoczekalnia(), &osoba{}
	q, ctx := nowaKolejkaTestowa(t, p, o)
	q.dodaj(bajty(10))
	q.dodaj(bajty(5))
	for _, chce := range []struct{ rozmiar, potem int }{{10, 5}, {5, 0}} {
		przed := p.czeka
		w, jest := q.pierwsza(ctx)
		if !jest || len(w.dane) != chce.rozmiar || p.czeka != przed {
			t.Errorf("w trakcie wysyłania: jest=%t, %d bajtów, czeka %d", jest, len(w.dane), p.czeka)
		}
		q.wyslana()
		if q.czeka != chce.potem || o.czeka != chce.potem || p.czeka != chce.potem {
			t.Errorf("po wysłaniu czeka %d, %d i %d, a miało %d", q.czeka, o.czeka, p.czeka, chce.potem)
		}
	}
}

func TestZamknietaKolejkaNieZajmujeMiejsca(t *testing.T) {
	p, o := nowaPoczekalnia(), &osoba{}
	q, _ := nowaKolejkaTestowa(t, p, o)
	q.dodaj(bajty(10))
	q.zamknij()
	q.dodaj(bajty(10))
	q.wyslana() // wysyłanie mogło trwać w chwili zamknięcia
	q.zamknij()
	if o.czeka != 0 || p.czeka != 0 || len(p.kolejki) != 0 {
		t.Errorf("czeka %d bajtów osoby i %d serwera, kolejek jest %d", o.czeka, p.czeka, len(p.kolejki))
	}
}

func TestKolejkaKonczySieZKontekstem(t *testing.T) {
	q, _ := nowaKolejkaTestowa(t, nowaPoczekalnia(), &osoba{})
	q.dodaj(bajty(1))
	ctx, przerwij := context.WithCancel(t.Context())
	przerwij()
	if _, jest := q.pierwsza(ctx); jest {
		t.Error("po końcu rozmowy kolejka oddała wiadomość")
	}
}

func TestStoWiadomosciWDowolnejSekundzie(t *testing.T) {
	var limit tempo
	start := time.Now()
	for i := range maksNaSekunde {
		if !limit.wolno(start.Add(time.Duration(i) * 9 * time.Millisecond)) {
			t.Fatalf("wiadomość %d odrzucona", i+1)
		}
	}
	if limit.wolno(start.Add(999 * time.Millisecond)) {
		t.Error("101. wiadomość w tej samej sekundzie przyjęta")
	}
	if !limit.wolno(start.Add(time.Second)) || limit.wolno(start.Add(time.Second)) {
		t.Error("po sekundzie od pierwszej wiadomości ma się zwolnić dokładnie jedno miejsce")
	}
}
