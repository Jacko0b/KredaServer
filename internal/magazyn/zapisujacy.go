// Zapisujący: jedna gorutyna, która zapisuje wszystkie czekające listy zmian w jednej transakcji.

package magazyn

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrZamkniety zwraca zapis po zamknięciu magazynu.
var ErrZamkniety = errors.New("magazyn jest zamknięty")

type zapisujacy struct {
	baza    *sql.DB
	kolejka chan zlecenie
	koniec  chan struct{} // zamknięty, gdy gorutyna skończyła

	// Każdy trwający zapis trzyma blokadę do odczytu, więc zamknij czeka na wszystkie, zanim zamknie kolejkę.
	trwajace  sync.RWMutex
	zamkniety bool
}

type zlecenie struct {
	lista Lista
	wynik chan<- wynikListy
}

type wynikListy struct {
	wersja int64
	err    error
}

func nowyZapisujacy(baza *sql.DB) *zapisujacy {
	z := &zapisujacy{baza: baza, kolejka: make(chan zlecenie), koniec: make(chan struct{})}
	go z.pracuj()
	return z
}

// Zapisz zapisuje całą listę albo nic i zwraca wersję tablicy po niej. Powtórzona lista niczego nie zmienia
// i zwraca tę samą wersję. Po przerwaniu ctx nie wiadomo, czy lista się zapisała, więc trzeba ją wysłać ponownie.
func (m *Magazyn) Zapisz(ctx context.Context, l Lista) (int64, error) {
	return m.zapisujacy.zapisz(ctx, l)
}

func (z *zapisujacy) zapisz(ctx context.Context, l Lista) (int64, error) {
	z.trwajace.RLock()
	defer z.trwajace.RUnlock()
	if z.zamkniety {
		return 0, ErrZamkniety
	}
	wynik := make(chan wynikListy, 1) // miejsce na wynik, na który po przerwaniu ctx nikt już nie czeka
	select {
	case z.kolejka <- zlecenie{lista: l, wynik: wynik}:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	select {
	case w := <-wynik:
		return w.wersja, w.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

// zamknij wraca, gdy wszystkie przyjęte listy są już w bazie.
func (z *zapisujacy) zamknij() {
	z.trwajace.Lock()
	defer z.trwajace.Unlock()
	if !z.zamkniety {
		z.zamkniety = true
		close(z.kolejka)
	}
	<-z.koniec
}

func (z *zapisujacy) pracuj() {
	defer close(z.koniec)
	for pierwsze := range z.kolejka {
		zlecenia := append([]zlecenie{pierwsze}, z.czekajace()...)
		// W transakcji są listy wielu osób, więc nie może jej przerwać kontekst żadnej z nich.
		wyniki, err := zapiszRazem(context.Background(), z.baza, zlecenia)
		for i, zl := range zlecenia {
			if err != nil {
				zl.wynik <- wynikListy{err: err}
			} else {
				zl.wynik <- wyniki[i]
			}
		}
	}
}

// czekajace odbiera z kolejki wszystko, co już w niej jest, i nie czeka na więcej.
func (z *zapisujacy) czekajace() (zlecenia []zlecenie) {
	for {
		select {
		case zl, otwarta := <-z.kolejka:
			if !otwarta {
				return zlecenia
			}
			zlecenia = append(zlecenia, zl)
		default:
			return zlecenia
		}
	}
}

// zapiszRazem zwraca osobny wynik dla każdej listy. Błąd oznacza, że nie zapisała się żadna.
func zapiszRazem(ctx context.Context, baza *sql.DB, zlecenia []zlecenie) ([]wynikListy, error) {
	tx, err := baza.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("początek zapisu: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // po udanym Commit nic nie robi

	teraz := time.Now()
	if err := usunStareSlady(ctx, tx, teraz); err != nil {
		return nil, fmt.Errorf("usuwanie starych śladów: %w", err)
	}
	wyniki := make([]wynikListy, len(zlecenia))
	for i, zl := range zlecenia {
		if wyniki[i], err = zapiszOsobno(ctx, tx, zl.lista, teraz); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("koniec zapisu: %w", err)
	}
	return wyniki, nil
}

// zapiszOsobno wycofuje błędną listę bez ruszania pozostałych. Zwrócony błąd psuje całą transakcję,
// a powód odrzucenia samej listy jest w wyniku.
func zapiszOsobno(ctx context.Context, tx *sql.Tx, l Lista, teraz time.Time) (wynikListy, error) {
	if _, err := tx.ExecContext(ctx, "SAVEPOINT lista"); err != nil {
		return wynikListy{}, err
	}
	wersja, errListy := zapiszListe(ctx, tx, l, teraz)
	if errListy != nil {
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO lista"); err != nil {
			return wynikListy{}, errors.Join(errListy, err)
		}
	}
	_, err := tx.ExecContext(ctx, "RELEASE lista")
	return wynikListy{wersja: wersja, err: errListy}, err
}
