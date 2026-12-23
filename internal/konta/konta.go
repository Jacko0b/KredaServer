// Package konta zarządza tablicami i dostępem do nich. Na razie tworzy tablice i sprawdza, czy istnieją:
// kont i praw jeszcze nie ma.
package konta

import (
	"context"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

// Konta korzysta z magazynu, do którego serwer HTTP nie ma dostępu.
type Konta struct {
	magazyn *magazyn.Magazyn
}

// Nowe zwraca serwis kont na otwartym magazynie.
func Nowe(m *magazyn.Magazyn) *Konta {
	return &Konta{magazyn: m}
}

// UtworzTablice zapisuje nową tablicę i zwraca jej identyfikator.
func (k *Konta) UtworzTablice(ctx context.Context) (uuid.UUID, error) {
	id := uuid.NewV4()
	return id, k.magazyn.DodajTablice(ctx, id)
}

// TablicaIstnieje mówi, czy jest tablica o tym identyfikatorze.
func (k *Konta) TablicaIstnieje(ctx context.Context, id uuid.UUID) (bool, error) {
	return k.magazyn.TablicaIstnieje(ctx, id)
}

// SprawdzBaze zwraca błąd, gdy dane są niedostępne.
func (k *Konta) SprawdzBaze(ctx context.Context) error {
	return k.magazyn.Sprawdz(ctx)
}
