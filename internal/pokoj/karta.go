// Karta: jedno połączenie WebSocket. Czyta wiadomości, wysyła to, co czeka w kolejce, i pilnuje, czy druga strona żyje.

package pokoj

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
	"uuid"

	"github.com/coder/websocket"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

const (
	coIlePodtrzymanie = 20 * time.Second       // tyle samo jest na odpowiedź
	coIlePuls         = 10 * time.Second       // przeglądarka uznaje połączenie za zerwane po 30 sekundach ciszy
	czasPozegnania    = 500 * time.Millisecond // potem serwer zrywa połączenie bez czekania na odpowiedź

	// Widok wysyła też karta, której nikt nie rusza, gdy podąża za inną osobą. Od działania mija trochę czasu, zanim widok
	// dotrze na serwer, a przy 14 dniach ważności sesji minuta zapasu nic nie znaczy.
	swiezeDzialanie = time.Minute
)

// Koniec ctx nie może przerywać samych operacji na połączeniu, bo biblioteka zerwałaby je bez podania powodu. Dlatego
// dostają one context.WithoutCancel, a te, które się zablokują, kończy Rozmawiaj po czasPozegnania.
type karta struct {
	ctx        context.Context // trwa tak długo jak rozmowa
	przerwij   context.CancelCauseFunc
	polaczenie *websocket.Conn
	pokoj      *pokoj
	osoba      *osoba
	kolejka    *kolejka

	doWczytania     chan struct{} // karta czeka na porcję kawałka
	porcjaWyslana   chan struct{} // ma miejsce na jedyną porcję w kolejce, więc wysyłanie na nic tu nie czeka
	koniecWysylania chan struct{} // zamknięty, gdy karta nic już nie wyśle

	// Pola niżej rusza tylko gorutyna pokoju.
	nr               int64
	kolor            int             // taki sam we wszystkich kartach osoby
	oglada           map[string]bool // nazwy kawałków, o których zmianach karta ma wiedzieć
	prosby           []prosba
	widok            *protokol.Widok // taki, jak przyszedł, a dzisiejszy daje widokPo
	widokOdebrano    time.Time
	kawalkiPodKursor []string
}

func nowaKarta(ctx context.Context, przerwij context.CancelCauseFunc, polaczenie *websocket.Conn, p *pokoj, o *osoba) *karta {
	return &karta{
		ctx:             ctx,
		przerwij:        przerwij,
		polaczenie:      polaczenie,
		pokoj:           p,
		osoba:           o,
		kolejka:         p.poczekalnia.nowaKolejka(o, przerwij),
		doWczytania:     make(chan struct{}, 1),
		porcjaWyslana:   make(chan struct{}, 1),
		koniecWysylania: make(chan struct{}),
	}
}

// rozmawiaj wraca, gdy połączenie jest zamknięte i nic już dla tej karty nie pracuje.
func (k *karta) rozmawiaj(sluchacz Sluchacz) {
	defer k.kolejka.zamknij()
	k.pokoj.zlec(func() { k.pokoj.dodaj(k) })
	defer k.pokoj.zlec(func() { k.pokoj.usun(k) })

	var grupa sync.WaitGroup
	defer grupa.Wait()
	grupa.Go(k.wysylaj)
	grupa.Go(k.wczytuj)
	grupa.Go(k.podtrzymuj)
	grupa.Go(k.pulsuj)
	grupa.Go(func() {
		<-k.ctx.Done()
		zegnaj(k.ctx, k.polaczenie)
	})
	k.czytaj(sluchacz)
}

// czytaj po końcu rozmowy nadal odbiera, ale już pomija wiadomości: przeglądarka musi odpowiedzieć na pożegnanie.
// Kończy się dopiero z połączeniem.
func (k *karta) czytaj(sluchacz Sluchacz) {
	for {
		_, dane, err := k.polaczenie.Read(context.WithoutCancel(k.ctx))
		if err != nil {
			k.przerwij(err)
			return
		}
		if k.ctx.Err() != nil {
			continue
		}
		if !k.osoba.tempo.wolno(time.Now()) {
			k.przerwij(errZaCzesto)
			continue
		}
		k.obsluz(dane, sluchacz)
	}
}

func (k *karta) obsluz(dane []byte, sluchacz Sluchacz) {
	wiadomosc, err := protokol.Czytaj(dane)
	if err != nil {
		lista, _ := wiadomosc.(protokol.ListaZmian) // inne wiadomości nie mają identyfikatora
		k.odrzuc(lista.ID, err)
		return
	}
	if jestDzialaniem(wiadomosc) {
		sluchacz.OdezwalaSie()
	}
	switch w := wiadomosc.(type) {
	case protokol.ListaZmian:
		k.pokoj.zapisz(k, w)
	case protokol.Kawalki:
		k.pokoj.zlec(func() { k.pokoj.pokazuj(k, w) })
	case protokol.Punkty:
		k.pokoj.zlec(func() { k.pokoj.przekazPunkty(k, w) })
	case protokol.Porzuc:
		k.pokoj.zlec(func() { k.pokoj.przekazPorzucenie(k, w) })
	case protokol.Laser:
		k.pokoj.zlec(func() { k.pokoj.przekazLaser(k, w) })
	case protokol.Kursor:
		k.pokoj.zlec(func() { k.pokoj.przekazKursor(k, w) })
	case protokol.Widok:
		if w.Przyblizenie != 0 {
			x, y := w.Srodek()
			sluchacz.Patrzy(x, y, w.Przyblizenie, time.Now().Add(-time.Duration(w.Temu)*time.Millisecond))
		}
		k.pokoj.zlec(func() { k.pokoj.przekazWidok(k, w) })
	}
}

// jestDzialaniem odróżnia wiadomość, za którą stoi osoba, od tej, którą karta mogła wysłać sama.
func jestDzialaniem(wiadomosc any) bool {
	switch w := wiadomosc.(type) {
	case protokol.Kawalki:
		return false // każdemu ruchowi osoby towarzyszy też widok
	case protokol.Widok:
		return w.Temu < swiezeDzialanie.Milliseconds()
	default:
		return true
	}
}

// widokPo podaje widok karty z temu powiększonym o czas od jego odebrania. Bez podanego widoku zwraca nil.
func (k *karta) widokPo(teraz time.Time) *protokol.Widok {
	if k.widok == nil {
		return nil
	}
	widok := *k.widok
	widok.Temu += teraz.Sub(k.widokOdebrano).Milliseconds()
	return &widok
}

func (k *karta) odrzuc(lista uuid.UUID, powod error) {
	k.wyslij(protokol.KodujBlad(lista, powod.Error(), errors.Is(powod, magazyn.ErrZaDuzaLista)))
}

// wyslij ustawia w kolejce wiadomość, której nie wolno pominąć. Przyjmuje wprost wynik funkcji protokol.Koduj….
func (k *karta) wyslij(dane []byte, err error) {
	if err != nil {
		k.zawiedz("kodowanie wiadomości", err)
		return
	}
	k.kolejka.dodaj(wiadomosc{dane: dane})
}

// zawiedz rozłącza kartę po błędzie serwera, żeby po powrocie poprosiła o wszystko jeszcze raz.
func (k *karta) zawiedz(co string, err error) {
	if k.ctx.Err() == nil { // po końcu rozmowy przerwane zapytania są zwyczajne
		slog.Error(co, "blad", err)
	}
	k.przerwij(errBladSerwera)
}

func (k *karta) wysylaj() {
	defer close(k.koniecWysylania)
	for {
		w, jest := k.kolejka.pierwsza(k.ctx)
		if !jest {
			return
		}
		if err := k.polaczenie.Write(context.WithoutCancel(k.ctx), websocket.MessageText, w.dane); err != nil {
			k.przerwij(err)
			return
		}
		k.kolejka.wyslana()
		if w.porcja {
			k.porcjaWyslana <- struct{}{}
		}
	}
}

func (k *karta) podtrzymuj() {
	zegar := time.NewTicker(coIlePodtrzymanie)
	defer zegar.Stop()
	for {
		select {
		case <-k.ctx.Done():
			return
		case <-zegar.C:
			ctx, anuluj := context.WithTimeout(context.WithoutCancel(k.ctx), coIlePodtrzymanie)
			err := k.polaczenie.Ping(ctx)
			anuluj()
			if err != nil {
				k.przerwij(errMilczy)
			}
		}
	}
}

// pulsuj mówi stronie, że połączenie działa, bo pingów przeglądarka jej nie pokazuje. Działa osobno od podtrzymuj, które
// czeka na odpowiedź.
func (k *karta) pulsuj() {
	zegar := time.NewTicker(coIlePuls)
	defer zegar.Stop()
	for {
		select {
		case <-k.ctx.Done():
			return
		case <-zegar.C:
			k.kolejka.dodajNaZywo(protokol.KodujPuls())
		}
	}
}
