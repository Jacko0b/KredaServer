// Testy wysyłania kawałków porcjami, także do kart, które ich nie odbierają albo znikają w trakcie.

package pokoj

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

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
		k := nowaKarta(ctx, przerwij, Polaczenie{}, pok, o)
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
		k := nowaKarta(ctx, przerwij, Polaczenie{}, pok.pokoj, &osoba{porcje: make(miejsca, maksPorcjiOsoby)})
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
				k := nowaKarta(ctx, przerwij, Polaczenie{}, pok.pokoj, o)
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
