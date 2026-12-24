// Osoby, które trzymają otwartą tablicę: koniec ich prawa kończy kontekst, więc nie trzeba pytać o nie bazy.

package konta

import (
	"context"
	"time"
)

// O usunięciu i wylogowaniu obecni dowiadują się od razu. Sprawdzanie co jakiś czas jest dla zmian, które robi osobna
// komenda albo upływ czasu: nowego hasła i wygaśnięcia sesji.
const coIleSprawdzac = 20 * time.Second

// obecnosc to jedna otwarta tablica jednej osoby.
type obecnosc struct {
	przepustka Przepustka
	przerwij   context.CancelFunc
}

// DopokiMaPrawo zwraca kontekst, który kończy się, gdy ta osoba zostanie usunięta z tablicy albo skończy się jej sesja.
// Gdy osoba wychodzi sama, trzeba wywołać zwróconą funkcję.
func (k *Konta) DopokiMaPrawo(ctx context.Context, p Przepustka) (context.Context, context.CancelFunc, error) {
	if p.Pusta() {
		return nil, nil, ErrPustaPrzepustka
	}
	ctx, przerwij := context.WithCancel(ctx)
	o := &obecnosc{przepustka: p, przerwij: przerwij}
	k.obecni.Store(o, nil)
	context.AfterFunc(ctx, func() { k.obecni.Delete(o) })

	// Dopiero teraz, bo utrata prawa między wydaniem przepustki a wpisem do obecnych nikogo by nie przerwała.
	if err := k.sprawdzPonownie(ctx, p); err != nil {
		przerwij()
		return nil, nil, err
	}
	go k.pilnuj(ctx, o)
	return ctx, przerwij, nil
}

// pilnuj kończy kontekst także po błędzie bazy, bo wtedy nie wiadomo, czy osoba ma jeszcze prawo.
func (k *Konta) pilnuj(ctx context.Context, o *obecnosc) {
	zegar := time.NewTicker(coIleSprawdzac)
	defer zegar.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-zegar.C:
			if k.sprawdzPonownie(ctx, o.przepustka) != nil {
				o.przerwij()
			}
		}
	}
}

func (k *Konta) sprawdzPonownie(ctx context.Context, p Przepustka) error {
	osoba, err := k.osobaZSesji(ctx, p.osoba.sesja)
	if err != nil {
		return err
	}
	_, err = k.WydajPrzepustke(ctx, osoba, p.tablica)
	return err
}

func (k *Konta) przerwijObecnych(dotyczy func(Przepustka) bool) {
	for wpis := range k.obecni.Range {
		if o := wpis.(*obecnosc); dotyczy(o.przepustka) {
			o.przerwij()
		}
	}
}
