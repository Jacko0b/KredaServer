// Osoby, które trzymają otwartą tablicę: koniec ich prawa kończy kontekst, więc nie trzeba pytać o nie bazy.
// Ich działania przedłużają sesję i zapisują, kiedy używały tablicy, a widok kart zostaje na następne wejście.

package konta

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

// O usunięciu i wylogowaniu obecni dowiadują się od razu. Sprawdzanie co jakiś czas jest dla zmian, które robi osobna
// komenda albo upływ czasu: nowego hasła i wygaśnięcia sesji.
const coIleSprawdzac = 20 * time.Second

// Obecnosc to jedna otwarta tablica jednej osoby.
type Obecnosc struct {
	konta             *Konta
	przepustka        Przepustka
	przerwij          context.CancelCauseFunc
	ostatnieDzialanie atomic.Int64 // milisekundy od 1970 roku; 0, gdy od sprawdzenia działania nie było

	// Pierwsze działanie nie czeka na zegar, bo krótka wizyta skończyłaby się przed sprawdzeniem.
	pierwszeDzialanie chan struct{}
	zglosPierwsze     sync.Once

	widok         atomic.Pointer[magazyn.OstatniWidok] // ostatni z karty, nil, dopóki go nie podała
	zapisWidoku   sync.Mutex                           // zapisy idą po kolei i chroni pole niżej
	zapisanyWidok *magazyn.OstatniWidok
}

// OdezwalaSie mówi, że osoba używa tablicy, więc jej sesja ma trwać, a tablica trafić na początek jej listy. Nie pyta
// bazy i nie czeka, więc można wołać ją często.
func (o *Obecnosc) OdezwalaSie() {
	o.ostatnieDzialanie.Store(time.Now().UnixMilli())
	o.zglosPierwsze.Do(func() { close(o.pierwszeDzialanie) })
}

// Wyszla trzeba wywołać, gdy osoba zamyka tablicę. Zapisuje jej ostatni widok, więc baza musi być jeszcze otwarta.
// Powtórzone nic nie zmienia.
func (o *Obecnosc) Wyszla() {
	if err := o.konta.zapiszWidok(context.Background(), o); err != nil {
		slog.Error("zapis ostatniego widoku", "blad", err)
	}
	o.przerwij(nil)
}

// DopokiMaPrawo zwraca kontekst, który kończy się, gdy ta osoba zostanie usunięta z tablicy albo skończy się jej sesja.
// Przyczyną jest wtedy context.Canceled. Każda inna to błąd serwera, po którym osoba może nadal mieć prawo.
func (k *Konta) DopokiMaPrawo(ctx context.Context, p Przepustka) (context.Context, *Obecnosc, error) {
	if p.Pusta() {
		return nil, nil, ErrPustaPrzepustka
	}
	ctx, przerwij := context.WithCancelCause(ctx)
	o := &Obecnosc{konta: k, przepustka: p, przerwij: przerwij, pierwszeDzialanie: make(chan struct{})}
	k.obecni.Store(o, nil)
	context.AfterFunc(ctx, func() { k.obecni.Delete(o) })

	// Dopiero teraz, bo utrata prawa między wydaniem przepustki a wpisem do obecnych nikogo by nie przerwała.
	if err := k.sprawdzPonownie(ctx, o); err != nil {
		przerwij(err)
		return nil, nil, err
	}
	go k.pilnuj(ctx, o)
	return ctx, o, nil
}

// pilnuj kończy kontekst także po błędzie bazy, bo wtedy nie wiadomo, czy osoba ma jeszcze prawo.
func (k *Konta) pilnuj(ctx context.Context, o *Obecnosc) {
	zegar := time.NewTicker(coIleSprawdzac)
	defer zegar.Stop()
	pierwszeDzialanie := o.pierwszeDzialanie
	for {
		select {
		case <-ctx.Done():
			return
		case <-pierwszeDzialanie:
			pierwszeDzialanie = nil // zamknięty kanał budziłby bez końca
		case <-zegar.C:
		}
		err := k.sprawdzPonownie(ctx, o)
		switch {
		case err == nil:
		case errors.Is(err, ErrBrakSesji), errors.Is(err, ErrBrakTablicy):
			o.przerwij(nil)
		case ctx.Err() == nil: // po wyjściu osoby przerwane zapytanie jest zwyczajne
			slog.Error("sprawdzanie prawa do otwartej tablicy", "blad", err)
			o.przerwij(err)
		}
	}
}

// sprawdzPonownie samo nie jest użyciem sesji, bo inaczej zapomniana karta przedłużałaby ją bez końca.
func (k *Konta) sprawdzPonownie(ctx context.Context, o *Obecnosc) error {
	osoba := o.przepustka.osoba
	sesja, err := k.waznaSesja(ctx, osoba.sesja)
	if err != nil {
		return err
	}
	if _, err := k.WydajPrzepustke(ctx, osoba, o.przepustka.tablica); err != nil {
		return err
	}
	// Przed warunkiem niżej, bo widok karty, która podąża za kimś, zmienia się także bez działania osoby.
	if err := k.zapiszWidok(ctx, o); err != nil {
		return err
	}
	dzialanie := o.ostatnieDzialanie.Swap(0)
	if dzialanie == 0 {
		return nil
	}
	if err := k.odnotujUzycie(ctx, osoba.sesja, sesja.Uzyto); err != nil {
		return err
	}
	// Chwila działania, a nie zapisu: inaczej druga karta mogłaby wyprzedzić tablicę użytą później.
	return k.magazyn.ZapiszOdwiedziny(ctx, o.przepustka.tablica, osoba.id, time.UnixMilli(dzialanie))
}

func (k *Konta) przerwijObecnych(dotyczy func(Przepustka) bool) {
	for wpis := range k.obecni.Range {
		if o := wpis.(*Obecnosc); dotyczy(o.przepustka) {
			o.przerwij(nil)
		}
	}
}
