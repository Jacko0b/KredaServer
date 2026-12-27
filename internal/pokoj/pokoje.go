// Package pokoj prowadzi rozmowę na żywo: kto jest na otwartej tablicy, co widzi i komu przekazać zmiany innych.
// Wiadomości opisuje PROTOKOL.md.
package pokoj

import (
	"context"
	"log/slog"
	"sync"
	"time"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/konta"
	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

const (
	czasPustegoPokoju = time.Minute
	maksKart          = 20 // jednej osoby, na wszystkich tablicach razem
	maksPozegnanOdmow = 20 // tylu odrzuconym kartom naraz serwer mówi, dlaczego ich nie wpuścił
)

// Pokoje pamięta otwarte tablice i osoby, które na nich są.
type Pokoje struct {
	magazyn     *magazyn.Magazyn
	rozmowy     sync.WaitGroup
	koniec      context.Context // skończony, gdy serwer kończy pracę
	zakoncz     context.CancelFunc
	zapisy      context.Context // skończony, gdy listy, które jeszcze czekają, mają zostać bez zapisu
	porzuc      context.CancelFunc
	porcje      miejsca
	zWygladem   miejsca
	odmowy      miejsca
	poczekalnia *poczekalnia

	blokada sync.Mutex // chroni pola niżej
	otwarte map[uuid.UUID]*otwarty
	osoby   map[int64]*osoba // według numeru konta
}

// otwarty to pokój razem z liczbą kart i ogłoszeń, które z niego korzystają.
type otwarty struct {
	*pokoj
	korzysta   int
	sprzatanie *time.Timer // zamyka pusty pokój
}

// osoba to jedno konto. Limity są wspólne dla wszystkich jej kart, a limit wiadomości działa też po wyjściu i powrocie.
type osoba struct {
	konto  int64
	nick   string
	karty  int
	wyszla time.Time // kiedy zamknęła ostatnią kartę
	tempo  tempo
	porcje miejsca
	czeka  int // bajtów na odebranie przez jej karty, chroni je blokada poczekalni
}

// Nowe zwraca serwis bez otwartych tablic.
func Nowe(m *magazyn.Magazyn) *Pokoje {
	koniec, zakoncz := context.WithCancel(context.Background())
	zapisy, porzuc := context.WithCancel(context.Background())
	return &Pokoje{
		magazyn:     m,
		koniec:      koniec,
		zakoncz:     zakoncz,
		zapisy:      zapisy,
		porzuc:      porzuc,
		porcje:      make(miejsca, maksPorcji),
		zWygladem:   make(miejsca, maksZWygladem),
		odmowy:      make(miejsca, maksPozegnanOdmow),
		poczekalnia: nowaPoczekalnia(),
		otwarte:     map[uuid.UUID]*otwarty{},
		osoby:       map[int64]*osoba{},
	}
}

// Sluchacz dowiaduje się, co osoba robi w jednej karcie. Pokój woła go po kolei, nigdy naraz.
type Sluchacz struct {
	// OdezwalaSie przychodzi po każdej wiadomości, która świadczy, że osoba używa tablicy.
	OdezwalaSie func()
	// Patrzy podaje środek widoku karty, przybliżenie i chwilę ostatniego działania osoby w niej.
	Patrzy func(x, y int64, przyblizenie float64, kiedy time.Time)
	// Konczy przychodzi po ostatniej wiadomości, a Zamknij czeka, aż wróci.
	Konczy func()
}

// Rozmawiaj prowadzi rozmowę z jedną kartą przeglądarki i wraca po zamknięciu połączenia. Koniec ctx oznacza,
// że osoba straciła prawo do tablicy, chyba że ma inną przyczynę niż context.Canceled.
func (p *Pokoje) Rozmawiaj(ctx context.Context, przepustka konta.Przepustka, polaczenie Polaczenie, sluchacz Sluchacz) {
	polaczenie.SetReadLimit(protokol.MaksRozmiar)
	ctx, przerwij := context.WithCancelCause(ctx)
	defer przerwij(nil)
	pok, o, err := p.wejdz(przepustka)
	if err != nil {
		przerwij(err)
		p.odmow(ctx, polaczenie)
		return
	}
	defer p.wyjdz(przepustka, pok)
	defer sluchacz.Konczy() // przed wyjdz, bo po nim serwer może już zamknąć bazę
	defer context.AfterFunc(p.koniec, func() { przerwij(errSerwerKonczy) })()

	nowaKarta(ctx, przerwij, polaczenie, pok.pokoj, o).rozmawiaj(sluchacz)
}

// odmow zamyka połączenie karty, której wejdz nie wpuścił. Takich kart nie liczy żaden limit osoby, a każda, która nie
// odpowiada na pożegnanie, zajmuje pamięć przez czasPozegnania. Dlatego ponad maksPozegnanOdmow serwer zrywa połączenie
// bez podania powodu.
func (p *Pokoje) odmow(ctx context.Context, polaczenie Polaczenie) {
	if !p.odmowy.zajmijWolne() {
		_ = polaczenie.CloseNow()
		return
	}
	defer p.odmowy.zwolnij()
	zegnaj(ctx, polaczenie)
}

// Zamknij kończy wszystkie rozmowy i czeka, aż listy zmian, które serwer już odebrał, będą w bazie. Po końcu ctx
// przestaje czekać: reszta list zostaje bez potwierdzenia, więc przeglądarki wyślą je ponownie.
func (p *Pokoje) Zamknij(ctx context.Context) {
	defer context.AfterFunc(ctx, func() { p.porzuc() })()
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
		o = &osoba{konto: przepustka.Konto(), nick: przepustka.Nick(), porcje: make(miejsca, maksPorcjiOsoby)}
		p.osoby[przepustka.Konto()] = o
	}
	if o.karty >= maksKart {
		return nil, nil, errZaDuzoKart
	}
	o.karty++
	if o.karty == 1 {
		p.odnotujOsoby()
	}

	pok, jest := p.otwarte[przepustka.Tablica()]
	if !jest {
		pok = &otwarty{pokoj: nowyPokoj(p, przepustka.Tablica())}
		p.otwarte[przepustka.Tablica()] = pok
	}
	pok.zajmij()
	p.rozmowy.Add(1)
	return pok, o, nil
}

func (p *Pokoje) wyjdz(przepustka konta.Przepustka, pok *otwarty) {
	defer p.rozmowy.Done()
	p.blokada.Lock()
	defer p.blokada.Unlock()
	p.pusc(przepustka.Tablica(), pok)
	o := p.osoby[przepustka.Konto()]
	o.karty--
	if o.karty == 0 {
		o.wyszla = time.Now()
		time.AfterFunc(oknoTempa, func() { p.zapomnij(o) })
		p.odnotujOsoby()
	}
}

// OglosNazwe wysyła kartom otwartym na tej tablicy jej nazwę z bazy. Wywołuje się ją po zapisie nowej.
func (p *Pokoje) OglosNazwe(przepustka konta.Przepustka) {
	if przepustka.Pusta() {
		return
	}
	p.blokada.Lock()
	pok, jest := p.otwarte[przepustka.Tablica()]
	if jest {
		pok.zajmij() // żeby pokój nie zniknął, zanim przyjmie zlecenie
	}
	p.blokada.Unlock()
	if !jest {
		return
	}
	// Bez blokady, bo pokój może być chwilę zajęty, a pozostałe nie mogą na niego czekać.
	pok.zlec(func() { pok.wyslijNazwe(pok.karty...) })
	p.blokada.Lock()
	defer p.blokada.Unlock()
	p.pusc(przepustka.Tablica(), pok)
}

// zajmij nie pozwala zamknąć pokoju, dopóki nie nastąpi pusc. Wymaga blokady Pokoi.
func (o *otwarty) zajmij() {
	o.korzysta++
	if o.sprzatanie != nil {
		o.sprzatanie.Stop()
	}
}

// pusc wymaga blokady Pokoi.
func (p *Pokoje) pusc(tablica uuid.UUID, pok *otwarty) {
	pok.korzysta--
	if pok.korzysta == 0 {
		pok.sprzatanie = time.AfterFunc(czasPustegoPokoju, func() { p.usunPusty(tablica, pok) })
	}
}

// zapomnij usuwa osobę dopiero wtedy, gdy żadna jej wiadomość nie liczy się już do limitu. Gdy osoba w tym czasie
// wróciła i znów wyszła, zrobi to minutnik z późniejszego wyjścia.
func (p *Pokoje) zapomnij(o *osoba) {
	p.blokada.Lock()
	defer p.blokada.Unlock()
	if o.karty == 0 && time.Since(o.wyszla) >= oknoTempa && p.osoby[o.konto] == o {
		delete(p.osoby, o.konto)
	}
}

// usunPusty sprawdza stan jeszcze raz, bo ktoś mógł wejść, gdy minutnik już zadziałał.
func (p *Pokoje) usunPusty(tablica uuid.UUID, pok *otwarty) {
	p.blokada.Lock()
	defer p.blokada.Unlock()
	if pok.korzysta == 0 && p.otwarte[tablica] == pok {
		delete(p.otwarte, tablica)
		pok.zamknij()
	}
}

// odnotujOsoby zapisuje zdarzenie, które właściciel serwera śledzi własnymi narzędziami.
func (p *Pokoje) odnotujOsoby() {
	ile := 0
	for _, o := range p.osoby {
		if o.karty > 0 {
			ile++
		}
	}
	slog.Info("zmieniła się liczba osób na tablicach", "zdarzenie", "osoby", "ile", ile)
}
