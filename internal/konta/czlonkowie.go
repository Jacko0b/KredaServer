// Członkowie tablicy: ich lista i usuwanie.

package konta

import (
	"context"
	"errors"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

// ErrWlascicielZostaje znaczy, że ktoś próbował usunąć właściciela z jego tablicy.
var ErrWlascicielZostaje = errors.New("właściciela nie można usunąć")

// Czlonkowie zwraca osoby, które mogą wejść na tablicę, najpierw właściciela.
func (k *Konta) Czlonkowie(ctx context.Context, p Przepustka) ([]magazyn.CzlonekTablicy, error) {
	if err := p.wymagajWlasciciela(); err != nil {
		return nil, err
	}
	return k.magazyn.CzlonkowieTablicy(ctx, p.tablica)
}

// UsunCzlonka zabiera osobie dostęp i od razu przerywa jej konteksty z DopokiMaPrawo. Powtórzone nic nie zmienia.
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
	k.przerwijObecnych(func(o Przepustka) bool { return o.tablica == p.tablica && o.osoba.id == konto })
	return nil
}
