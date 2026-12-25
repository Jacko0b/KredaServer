// Testy limitów wspólnych dla wielu kart: kto traci połączenie, gdy brakuje miejsca osobie albo całemu serwerowi.

package pokoj

import (
	"context"
	"maps"
	"testing"
	"testing/synctest"
	"time"
)

func TestPonadLimitOsobyOdpadaKartaKtoraNajdluzejNieOdbiera(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, o := nowaPoczekalnia(), &osoba{}
		odbiera, ctxOdbiera := nowaKolejkaTestowa(t, p, o)
		milczy, ctxMilczy := nowaKolejkaTestowa(t, p, o)
		odbiera.dodaj(bajty(1))
		odbiera.dodaj(bajty(1))
		time.Sleep(time.Second)
		milczy.dodaj(bajty(1))
		time.Sleep(time.Second)
		odbiera.wyslana()

		for p.czeka+maksKarty <= maksOsoby {
			q, _ := nowaKolejkaTestowa(t, p, o)
			q.dodaj(bajty(maksKarty))
		}
		if ctxMilczy.Err() != nil {
			t.Fatal("karta odpadła, zanim zabrakło miejsca")
		}
		nowa, ctxNowa := nowaKolejkaTestowa(t, p, o)
		nowa.dodaj(bajty(maksOsoby - o.czeka + 1))
		if ctxMilczy.Err() == nil || ctxOdbiera.Err() != nil || ctxNowa.Err() != nil {
			t.Errorf("odpadły: milcząca %t, odbierająca %t, nowa %t",
				ctxMilczy.Err() != nil, ctxOdbiera.Err() != nil, ctxNowa.Err() != nil)
		}
	})
}

func TestPonadLimitSerweraTraciOsobaKtoraZajmujeNajwiecej(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := nowaPoczekalnia()
		skromna, ctxSkromna := nowaKolejkaTestowa(t, p, &osoba{})
		skromna.dodaj(bajty(1)) // czeka najdłużej, ale zajmuje najmniej
		time.Sleep(time.Second)

		chciwa := &osoba{}
		dawna, ctxDawna := nowaKolejkaTestowa(t, p, chciwa)
		dawna.dodaj(bajty(1))
		time.Sleep(time.Second)
		for range 2 {
			q, _ := nowaKolejkaTestowa(t, p, chciwa)
			q.dodaj(bajty(maksKarty))
		}
		var ctxPozostalych []context.Context
		for p.czeka < maksSerwera {
			q, ctx := nowaKolejkaTestowa(t, p, &osoba{})
			ctxPozostalych = append(ctxPozostalych, ctx)
			q.dodaj(bajty(min(maksKarty, maksSerwera-p.czeka)))
		}
		if ctxDawna.Err() != nil {
			t.Fatal("karta odpadła, zanim zabrakło miejsca")
		}

		skromna.dodaj(bajty(1))
		if ctxDawna.Err() == nil || ctxSkromna.Err() != nil {
			t.Errorf("odpadły: najdawniejsza karta zajmującej najwięcej %t, zajmująca najmniej %t",
				ctxDawna.Err() != nil, ctxSkromna.Err() != nil)
		}
		for i, ctx := range ctxPozostalych {
			if ctx.Err() != nil {
				t.Errorf("odpadła osoba %d, która zajmuje mniej", i)
			}
		}
		if p.czeka != maksSerwera {
			t.Errorf("na serwerze czeka %d bajtów, a miało %d", p.czeka, maksSerwera)
		}
	})
}

func TestGdyOsobyZajmujaTyleSamoOdpadaKartaKtoraNajdluzejNieOdbiera(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := nowaPoczekalnia()
		var ctxOsob []context.Context
		for range maksSerwera/maksKarty + 1 {
			q, ctx := nowaKolejkaTestowa(t, p, &osoba{})
			ctxOsob = append(ctxOsob, ctx)
			q.dodaj(bajty(maksKarty))
			time.Sleep(time.Second)
		}
		for i, ctx := range ctxOsob {
			if odpadla := ctx.Err() != nil; odpadla != (i == 0) {
				t.Errorf("osoba %d odpadła: %t", i, odpadla)
			}
		}
	})
}

func TestWracajaceKartyNieRozlaczajaOsobyKtoraOdbieraPorcje(t *testing.T) {
	const porcja = 512 << 10
	synctest.Test(t, func(t *testing.T) {
		p := nowaPoczekalnia()
		odbiera, ctxOdbiera := nowaKolejkaTestowa(t, p, &osoba{})
		odbiera.dodaj(bajty(porcja))
		time.Sleep(5 * time.Second) // wolne łącze: porcja jest w trakcie wysyłania

		var nieodbierajace []*osoba
		for range 9 {
			nieodbierajace = append(nieodbierajace, &osoba{})
		}
		karty := map[context.Context]*osoba{}
		dolacz := func(o *osoba) {
			q, ctx := nowaKolejkaTestowa(t, p, o)
			karty[ctx] = o
			q.dodaj(bajty(porcja))
		}
		for _, o := range nieodbierajace {
			for range maksPorcjiOsoby {
				dolacz(o)
			}
		}
		powroty := 0
		for range 100 {
			time.Sleep(10 * time.Millisecond)
			for ctx, o := range maps.Clone(karty) {
				if ctx.Err() != nil {
					delete(karty, ctx)
					dolacz(o)
					powroty++
				}
			}
			if ctxOdbiera.Err() != nil {
				t.Fatalf("po %d powrotach odpadła osoba, która odbiera", powroty)
			}
			if p.czeka > maksSerwera {
				t.Fatalf("na serwerze czeka %d bajtów", p.czeka)
			}
		}
		if powroty < 100 {
			t.Errorf("w 100 rundach karty wróciły tylko %d razy, więc limit nie działał bez przerwy", powroty)
		}
	})
}
