// Zapisujący: jedna gorutyna, która łączy czekające listy zmian w transakcje o ograniczonym koszcie.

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
	zapis Zapis
	wpisy int // koszt listy, także odrzuconej
	err   error
}

func nowyZapisujacy(baza *sql.DB) *zapisujacy {
	z := &zapisujacy{baza: baza, kolejka: make(chan zlecenie), koniec: make(chan struct{})}
	go z.pracuj()
	return z
}

// Zapisz zapisuje całą listę albo nic. Powtórzona lista niczego nie zmienia i zwraca tę samą wersję. Po przerwaniu ctx
// nie wiadomo, czy lista się zapisała, więc trzeba ją wysłać ponownie.
func (m *Magazyn) Zapisz(ctx context.Context, l Lista) (Zapis, error) {
	return m.zapisujacy.zapisz(ctx, l)
}

func (z *zapisujacy) zapisz(ctx context.Context, l Lista) (Zapis, error) {
	z.trwajace.RLock()
	defer z.trwajace.RUnlock()
	if z.zamkniety {
		return Zapis{}, ErrZamkniety
	}
	if err := ctx.Err(); err != nil { // select niżej mógłby mimo to oddać listę wolnemu zapisującemu
		return Zapis{}, err
	}
	wynik := make(chan wynikListy, 1) // miejsce na wynik, na który po przerwaniu ctx nikt już nie czeka
	select {
	case z.kolejka <- zlecenie{lista: l, wynik: wynik}:
	case <-ctx.Done():
		return Zapis{}, ctx.Err()
	}
	select {
	case w := <-wynik:
		return w.zapis, w.err
	case <-ctx.Done():
		return Zapis{}, ctx.Err()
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
		// W transakcji są listy wielu osób, więc nie może jej przerwać kontekst żadnej z nich.
		zlecenia, wyniki, err := z.zapiszRazem(context.Background(), pierwsze)
		for i, zl := range zlecenia {
			if err != nil {
				zl.wynik <- wynikListy{err: err}
			} else {
				zl.wynik <- wyniki[i]
			}
		}
	}
}

// zapiszRazem kasuje porcję starych śladów i dawno usuniętych elementów i zapisuje w tej samej transakcji pierwsze zlecenie
// oraz następne z kolejki, dopóki jakieś czeka, a skasowanych i zmienionych wpisów jest razem mniej niż maksWpisow. Zwraca wzięte zlecenia
// i wynik każdego. Błąd oznacza, że nie zapisało się żadne.
func (z *zapisujacy) zapiszRazem(ctx context.Context, pierwsze zlecenie) ([]zlecenie, []wynikListy, error) {
	zlecenia := []zlecenie{pierwsze}
	tx, err := z.baza.BeginTx(ctx, nil)
	if err != nil {
		return zlecenia, nil, fmt.Errorf("początek zapisu: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // po udanym Commit nic nie robi

	teraz := time.Now()
	wpisy, err := usunStareSlady(ctx, tx, teraz)
	if err != nil {
		return zlecenia, nil, fmt.Errorf("usuwanie starych śladów: %w", err)
	}
	usuniete, err := skasujDawnoUsuniete(ctx, tx, teraz)
	if err != nil {
		return zlecenia, nil, fmt.Errorf("kasowanie dawno usuniętych elementów: %w", err)
	}
	wpisy += usuniete
	var wyniki []wynikListy
	for len(wyniki) < len(zlecenia) {
		wynik, err := zapiszOsobno(ctx, tx, zlecenia[len(wyniki)].lista, teraz)
		if err != nil {
			return zlecenia, nil, err
		}
		wyniki = append(wyniki, wynik)
		wpisy += wynik.wpisy
		if wpisy < maksWpisow {
			zlecenia = append(zlecenia, z.czekajace()...)
		}
	}
	if err := tx.Commit(); err != nil {
		return zlecenia, nil, fmt.Errorf("koniec zapisu: %w", err)
	}
	return zlecenia, wyniki, nil
}

// czekajace odbiera z kolejki jedno zlecenie, a gdy żadne nie czeka, nie zwraca niczego.
func (z *zapisujacy) czekajace() []zlecenie {
	select {
	case zl, otwarta := <-z.kolejka:
		if otwarta {
			return []zlecenie{zl}
		}
	default:
	}
	return nil
}

// zapiszOsobno wycofuje błędną listę bez ruszania pozostałych. Zwrócony błąd psuje całą transakcję,
// a powód odrzucenia samej listy jest w wyniku.
func zapiszOsobno(ctx context.Context, tx *sql.Tx, l Lista, teraz time.Time) (wynikListy, error) {
	if _, err := tx.ExecContext(ctx, "SAVEPOINT lista"); err != nil {
		return wynikListy{}, err
	}
	zapis, wpisy, errListy := zapiszListe(ctx, tx, l, teraz)
	if errListy != nil {
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO lista"); err != nil {
			return wynikListy{}, errors.Join(errListy, err)
		}
	}
	_, err := tx.ExecContext(ctx, "RELEASE lista")
	return wynikListy{zapis: zapis, wpisy: wpisy, err: errListy}, err
}
