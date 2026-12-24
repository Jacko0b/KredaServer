// Package pokoj prowadzi rozmowę na żywo: kto jest na otwartej tablicy, co widzi i komu przekazać zmiany innych.
// Wiadomości opisuje PROTOKOL.md.
package pokoj

import (
	"context"
	"log/slog"
	"sync"
	"time"
	"uuid"

	"github.com/coder/websocket"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

const (
	czasPustegoPokoju = time.Minute
	maksKart          = 20 // jednej osoby, na wszystkich tablicach razem
)

// Pokoje pamięta otwarte tablice i osoby, które na nich są.
type Pokoje struct {
	magazyn *magazyn.Magazyn
	rozmowy sync.WaitGroup
	koniec  context.Context // skończony, gdy serwer kończy pracę
	zakoncz context.CancelFunc

	blokada sync.Mutex // chroni pola niżej
	otwarte map[uuid.UUID]*otwarty
	osoby   map[int64]*osoba // według numeru konta
}

// otwarty to pokój razem z liczbą kart, które z niego korzystają.
type otwarty struct {
	*pokoj
	karty      int
	sprzatanie *time.Timer // zamyka pusty pokój
}

// osoba to jedno konto. Limit wiadomości jest wspólny dla wszystkich jej kart.
type osoba struct {
	konto int64
	nick  string
	karty int
	tempo tempo
}

// Nowe zwraca serwis bez otwartych tablic.
func Nowe(m *magazyn.Magazyn) *Pokoje {
	koniec, zakoncz := context.WithCancel(context.Background())
	return &Pokoje{
		magazyn: m,
		koniec:  koniec,
		zakoncz: zakoncz,
		otwarte: map[uuid.UUID]*otwarty{},
		osoby:   map[int64]*osoba{},
	}
}

// Rozmawiaj prowadzi rozmowę z jedną kartą przeglądarki i wraca po zamknięciu połączenia. Koniec ctx oznacza,
// że osoba straciła prawo do tablicy.
func (p *Pokoje) Rozmawiaj(ctx context.Context, przepustka konta.Przepustka, polaczenie *websocket.Conn) {
	polaczenie.SetReadLimit(protokol.MaksRozmiar)
	ctx, przerwij := context.WithCancelCause(ctx)
	defer przerwij(nil)
	pok, o, err := p.wejdz(przepustka)
	if err != nil {
		przerwij(err)
		zegnaj(ctx, polaczenie)
		return
	}
	defer p.wyjdz(przepustka, pok)
	defer context.AfterFunc(p.koniec, func() { przerwij(errSerwerKonczy) })()

	nowaKarta(ctx, przerwij, polaczenie, pok.pokoj, o).rozmawiaj()
}

// Zamknij kończy wszystkie rozmowy. Wraca, gdy listy zmian, które serwer już odebrał, są w bazie.
func (p *Pokoje) Zamknij() {
	p.blokada.Lock()
	p.zakoncz()
	p.blokada.Unlock()
	p.rozmowy.Wait()
}

func (p *Pokoje) wejdz(przepustka konta.Przepustka) (*otwarty, *osoba, error) {
	if przepustka.Pusta() {
		return nil, nil, errBrakPrawa
	}
	p.blokada.Lock()
	defer p.blokada.Unlock()
	if p.koniec.Err() != nil {
		return nil, nil, errSerwerKonczy
	}
	o, jest := p.osoby[przepustka.Konto()]
	if !jest {
		o = &osoba{konto: przepustka.Konto(), nick: przepustka.Nick()}
		p.osoby[przepustka.Konto()] = o
		p.odnotujOsoby()
	}
	if o.karty >= maksKart {
		return nil, nil, errZaDuzoKart
	}
	o.karty++

	pok, jest := p.otwarte[przepustka.Tablica()]
	if !jest {
		pok = &otwarty{pokoj: nowyPokoj(p.magazyn, przepustka.Tablica())}
		p.otwarte[przepustka.Tablica()] = pok
	}
	pok.karty++
	if pok.sprzatanie != nil {
		pok.sprzatanie.Stop()
	}
	p.rozmowy.Add(1)
	return pok, o, nil
}

func (p *Pokoje) wyjdz(przepustka konta.Przepustka, pok *otwarty) {
	defer p.rozmowy.Done()
	p.blokada.Lock()
	defer p.blokada.Unlock()
	pok.karty--
	if pok.karty == 0 {
		pok.sprzatanie = time.AfterFunc(czasPustegoPokoju, func() { p.usunPusty(przepustka.Tablica(), pok) })
	}
	o := p.osoby[przepustka.Konto()]
	o.karty--
	if o.karty == 0 {
		delete(p.osoby, przepustka.Konto())
		p.odnotujOsoby()
	}
}

// usunPusty sprawdza stan jeszcze raz, bo ktoś mógł wejść, gdy minutnik już zadziałał.
func (p *Pokoje) usunPusty(tablica uuid.UUID, pok *otwarty) {
	p.blokada.Lock()
	defer p.blokada.Unlock()
	if pok.karty == 0 && p.otwarte[tablica] == pok {
		delete(p.otwarte, tablica)
		pok.zamknij()
	}
}

// odnotujOsoby zapisuje zdarzenie, które właściciel serwera śledzi własnymi narzędziami.
func (p *Pokoje) odnotujOsoby() {
	slog.Info("zmieniła się liczba osób na tablicach", "zdarzenie", "osoby", "ile", len(p.osoby))
}
