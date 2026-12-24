// Osoby, które trzymają otwartą tablicę: koniec ich prawa kończy kontekst, więc nie trzeba pytać o nie bazy.

package konta

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"
)

// O usunięciu i wylogowaniu obecni dowiadują się od razu. Sprawdzanie co jakiś czas jest dla zmian, które robi osobna
// komenda albo upływ czasu: nowego hasła i wygaśnięcia sesji.
const coIleSprawdzac = 20 * time.Second

// Obecnosc to jedna otwarta tablica jednej osoby.
type Obecnosc struct {
	przepustka  Przepustka
	przerwij    context.CancelCauseFunc
	odezwalaSie atomic.Bool // od ostatniego sprawdzenia
}

// OdezwalaSie mówi, że osoba używa tablicy, więc jej sesja ma trwać. Nie pyta bazy, więc można wołać ją często.
func (o *Obecnosc) OdezwalaSie() {
	o.odezwalaSie.Store(true)
}

// Wyszla trzeba wywołać, gdy osoba zamyka tablicę.
func (o *Obecnosc) Wyszla() {
	o.przerwij(nil)
}

// DopokiMaPrawo zwraca kontekst, który kończy się, gdy ta osoba zostanie usunięta z tablicy albo skończy się jej sesja.
// Przyczyną jest wtedy context.Canceled. Każda inna to błąd serwera, po którym osoba może nadal mieć prawo.
func (k *Konta) DopokiMaPrawo(ctx context.Context, p Przepustka) (context.Context, *Obecnosc, error) {
	if p.Pusta() {
		return nil, nil, ErrPustaPrzepustka
	}
	ctx, przerwij := context.WithCancelCause(ctx)
	o := &Obecnosc{przepustka: p, przerwij: przerwij}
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
	for {
		select {
		case <-ctx.Done():
			return
		case <-zegar.C:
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
	if o.odezwalaSie.Swap(false) {
		return k.odnotujUzycie(ctx, osoba.sesja, sesja.Uzyto)
	}
	return nil
}

func (k *Konta) przerwijObecnych(dotyczy func(Przepustka) bool) {
	for wpis := range k.obecni.Range {
		if o := wpis.(*Obecnosc); dotyczy(o.przepustka) {
			o.przerwij(nil)
		}
	}
}
