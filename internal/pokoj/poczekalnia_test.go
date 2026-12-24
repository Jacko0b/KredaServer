// Testy limitów wspólnych dla wielu kart: kto traci połączenie, gdy brakuje miejsca osobie albo całemu serwerowi.

package pokoj

import (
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

func TestPonadLimitSerweraTraciTenKtoZajmujeNajwiecej(t *testing.T) {
	p := nowaPoczekalnia()
	spokojna, ctxSpokojna := nowaKolejkaTestowa(t, p, &osoba{})
	spokojna.dodaj(bajty(1)) // czeka najdłużej, ale zajmuje najmniej
	var chciwe []*osoba
	for range 2 * maksSerwera / maksOsoby {
		o := &osoba{}
		chciwe = append(chciwe, o)
		for range maksKart {
			q, _ := nowaKolejkaTestowa(t, p, o)
			q.dodaj(bajty(maksOsoby / maksKart))
			if p.czeka > maksSerwera {
				t.Fatalf("na serwerze czeka %d bajtów", p.czeka)
			}
		}
	}
	spokojna.dodaj(bajty(maksNaZywo))
	if ctxSpokojna.Err() != nil {
		t.Error("odpadła osoba, która zajmuje najmniej")
	}
	for i, o := range chciwe {
		if o.czeka == 0 {
			t.Errorf("osoba %d straciła wszystkie karty, choć inni zajmowali tyle samo", i)
		}
	}
}
