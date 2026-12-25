// Testy limitów wspólnych dla wielu kart: kto traci połączenie, gdy brakuje miejsca osobie albo całemu serwerowi.

package pokoj

import (
	"context"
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

func TestPonadLimitSerweraOdpadaKartaKtoraNajdluzejNieOdbiera(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := nowaPoczekalnia()
		odbiera, ctxOdbiera := nowaKolejkaTestowa(t, p, &osoba{})
		odbiera.dodaj(bajty(1))
		odbiera.dodaj(bajty(maksKarty - 1)) // zajmuje najwięcej, ile może jedna karta
		time.Sleep(time.Second)
		milczy, ctxMilczy := nowaKolejkaTestowa(t, p, &osoba{})
		milczy.dodaj(bajty(1))
		time.Sleep(time.Second)
		odbiera.wyslana()

		var ctxPozostalych []context.Context
		dodajOsobe := func(ile int) {
			q, ctx := nowaKolejkaTestowa(t, p, &osoba{})
			ctxPozostalych = append(ctxPozostalych, ctx)
			q.dodaj(bajty(ile))
		}
		for p.czeka < maksSerwera {
			dodajOsobe(min(maksKarty, maksSerwera-p.czeka))
		}
		if ctxMilczy.Err() != nil {
			t.Fatal("karta odpadła, zanim zabrakło miejsca")
		}
		dodajOsobe(1)
		if ctxMilczy.Err() == nil || ctxOdbiera.Err() != nil {
			t.Errorf("odpadły: milcząca %t, odbierająca %t", ctxMilczy.Err() != nil, ctxOdbiera.Err() != nil)
		}
		for i, ctx := range ctxPozostalych {
			if ctx.Err() != nil {
				t.Errorf("odpadła osoba %d, która czekała krócej", i)
			}
		}
		if p.czeka != maksSerwera {
			t.Errorf("na serwerze czeka %d bajtów, a miało %d", p.czeka, maksSerwera)
		}
	})
}
