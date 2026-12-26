// Ostatni widok osoby na tablicy: otwarta karta trzyma go w pamięci, do bazy trafia co pewien czas i przy wyjściu,
// a przy następnym wejściu dostaje go tylko ta sama osoba.

package konta

import (
	"context"
	"errors"
	"time"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

// Patrzy przyjmuje widok karty: jego środek, przybliżenie i chwilę ostatniego działania osoby w tej karcie. Nie pyta
// bazy i nie czeka. Wywołania dla jednej obecności nie mogą iść naraz.
func (o *Obecnosc) Patrzy(x, y int64, przyblizenie float64, kiedy time.Time) {
	// Karta, która tylko podąża, liczy chwilę działania z opóźnieniem łącza, więc ta mogłaby się cofnąć.
	if poprzedni := o.widok.Load(); poprzedni != nil && kiedy.Before(poprzedni.Kiedy) {
		kiedy = poprzedni.Kiedy
	}
	o.widok.Store(&magazyn.OstatniWidok{X: x, Y: y, Przyblizenie: przyblizenie, Kiedy: kiedy})
}

// zapiszWidok zapisuje widok, który zmienił się od poprzedniego zapisu.
func (k *Konta) zapiszWidok(ctx context.Context, o *Obecnosc) error {
	o.zapisWidoku.Lock()
	defer o.zapisWidoku.Unlock()
	widok := o.widok.Load()
	if widok == o.zapisanyWidok {
		return nil
	}
	err := k.magazyn.ZapiszOstatniWidok(ctx, o.przepustka.tablica, o.przepustka.osoba.id, *widok)
	if err == nil {
		o.zapisanyWidok = widok
	}
	return err
}

// OstatniWidok zwraca widok, na którym osoba z przepustki zostawiła tablicę, albo nil, gdy żadnego nie było. Liczą się
// też jej karty, które są jeszcze otwarte.
func (k *Konta) OstatniWidok(ctx context.Context, p Przepustka) (*magazyn.OstatniWidok, error) {
	if p.Pusta() {
		return nil, ErrPustaPrzepustka
	}
	// Najpierw karty, potem baza: karta znika z obecnych dopiero po zapisie, więc widok nie umknie między nimi.
	var otwarty *magazyn.OstatniWidok
	for wpis := range k.obecni.Range {
		o := wpis.(*Obecnosc)
		if o.przepustka.osoba.id == p.osoba.id && o.przepustka.tablica == p.tablica {
			otwarty = nowszy(otwarty, o.widok.Load())
		}
	}
	zapisany, err := k.magazyn.OstatniWidok(ctx, p.tablica, p.osoba.id)
	if errors.Is(err, magazyn.ErrBrak) {
		return otwarty, nil
	}
	if err != nil {
		return nil, err
	}
	return nowszy(&zapisany, otwarty), nil
}

// nowszy zwraca widok z późniejszego działania, a przy równym czasie drugi. Każdy z nich może być nil.
func nowszy(a, b *magazyn.OstatniWidok) *magazyn.OstatniWidok {
	if a == nil || b != nil && !b.Kiedy.Before(a.Kiedy) {
		return b
	}
	return a
}
