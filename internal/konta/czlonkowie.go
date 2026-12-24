// Członkowie tablicy: ich lista, usuwanie i wiadomość o usunięciu dla tych, którzy trzymają otwartą tablicę.

package konta

import (
	"context"
	"errors"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

// ErrWlascicielZostaje znaczy, że ktoś próbował usunąć właściciela z jego tablicy.
var ErrWlascicielZostaje = errors.New("właściciela nie można usunąć")

// obecnosc to jedna osoba na otwartej tablicy.
type obecnosc struct {
	tablica  uuid.UUID
	konto    int64
	przerwij context.CancelFunc
}

// Czlonkowie zwraca osoby, które mogą wejść na tablicę, najpierw właściciela.
func (k *Konta) Czlonkowie(ctx context.Context, p Przepustka) ([]magazyn.CzlonekTablicy, error) {
	if err := p.wymagajWlasciciela(); err != nil {
		return nil, err
	}
	return k.magazyn.CzlonkowieTablicy(ctx, p.tablica)
}

// UsunCzlonka zabiera osobie dostęp i od razu przerywa jej konteksty z DopokiCzlonek. Powtórzone nic nie zmienia.
func (k *Konta) UsunCzlonka(ctx context.Context, p Przepustka, konto int64) error {
	if err := p.wymagajWlasciciela(); err != nil {
		return err
	}
	if konto == p.osoba.id {
		return ErrWlascicielZostaje
	}
	if err := k.magazyn.UsunCzlonka(ctx, p.tablica, konto); err != nil {
		return err
	}
	for wpis := range k.obecni.Range {
		if o := wpis.(*obecnosc); o.tablica == p.tablica && o.konto == konto {
			o.przerwij()
		}
	}
	return nil
}

// DopokiCzlonek zwraca kontekst, który kończy się, gdy ta osoba zostanie usunięta z tablicy. Dzięki niemu pokój
// rozłączy ją bez pytania bazy. Gdy osoba wychodzi sama, trzeba wywołać zwróconą funkcję.
func (k *Konta) DopokiCzlonek(ctx context.Context, p Przepustka) (context.Context, context.CancelFunc, error) {
	if p.pusta() {
		return nil, nil, ErrPustaPrzepustka
	}
	ctx, przerwij := context.WithCancel(ctx)
	o := &obecnosc{tablica: p.tablica, konto: p.osoba.id, przerwij: przerwij}
	k.obecni.Store(o, nil)
	context.AfterFunc(ctx, func() { k.obecni.Delete(o) })

	// Dopiero teraz, bo usunięcie między wydaniem przepustki a wpisem do obecnych nikogo by nie przerwało.
	if _, err := k.WydajPrzepustke(ctx, p.osoba, p.tablica); err != nil {
		przerwij()
		return nil, nil, err
	}
	return ctx, przerwij, nil
}
