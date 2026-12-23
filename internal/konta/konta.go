// Package konta decyduje, kto może wejść i co może zrobić: konta, sesje, tablice i przepustki na nie.
package konta

import (
	"context"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

// Konta korzysta z magazynu, do którego serwer HTTP nie ma dostępu.
type Konta struct {
	magazyn *magazyn.Magazyn
	hasla   hasla
	hamulec *hamulec
}

// Nowe zwraca serwis kont na otwartym magazynie.
func Nowe(m *magazyn.Magazyn) *Konta {
	return &Konta{magazyn: m, hasla: noweHasla(), hamulec: nowyHamulec()}
}

// SprawdzBaze zwraca błąd, gdy dane są niedostępne.
func (k *Konta) SprawdzBaze(ctx context.Context) error {
	return k.magazyn.Sprawdz(ctx)
}
