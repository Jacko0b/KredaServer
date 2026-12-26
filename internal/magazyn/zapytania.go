// Wspólne kroki zapytań: transakcja, czytanie wierszy, liczenie zmienionych i zamiana wyniku bez wierszy w błąd.

package magazyn

import (
	"context"
	"database/sql"
	"errors"
)

// pytajacy to baza albo trwająca w niej transakcja.
type pytajacy interface {
	QueryContext(ctx context.Context, zapytanie string, argumenty ...any) (*sql.Rows, error)
}

// poWierszach wykonuje zapytanie i oddaje funkcji czytaj kolejne wiersze, dopóki ta chce następnych.
func poWierszach(ctx context.Context, baza pytajacy, czytaj func(*sql.Rows) (dalej bool, err error), zapytanie string, argumenty ...any) error {
	wiersze, err := baza.QueryContext(ctx, zapytanie, argumenty...)
	if err != nil {
		return err
	}
	defer func() { _ = wiersze.Close() }() // błąd odczytu zwraca Err
	for wiersze.Next() {
		dalej, err := czytaj(wiersze)
		if err != nil || !dalej {
			return err
		}
	}
	return wiersze.Err()
}

// zbierz wykonuje zapytanie i zwraca to, co czytaj odczyta ze wszystkich wierszy. Bez wierszy lista jest nil.
func zbierz[T any](ctx context.Context, baza pytajacy, czytaj func(*sql.Rows) (T, error), zapytanie string, argumenty ...any) ([]T, error) {
	var lista []T
	err := poWierszach(ctx, baza, func(wiersz *sql.Rows) (bool, error) {
		element, err := czytaj(wiersz)
		lista = append(lista, element)
		return true, err
	}, zapytanie, argumenty...)
	if err != nil {
		return nil, err
	}
	return lista, nil
}

// wTransakcji zapisuje wszystko, co zrobi podana funkcja, albo nic.
func wTransakcji(ctx context.Context, baza *sql.DB, zapisz func(*sql.Tx) error) error {
	tx, err := baza.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // po udanym Commit nic nie robi
	if err := zapisz(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// ileZmienionych przyjmuje wprost to, co zwraca ExecContext, i mówi, ile wierszy zmieniło polecenie.
func ileZmienionych(wynik sql.Result, err error) (int, error) {
	if err != nil {
		return 0, err
	}
	ile, err := wynik.RowsAffected()
	return int(ile), err
}

// zmieniono zamienia zapis, który nie ruszył żadnego wiersza, w podany błąd.
func zmieniono(wynik sql.Result, err, gdyNic error) error {
	ile, err := ileZmienionych(wynik, err)
	if err == nil && ile == 0 {
		return gdyNic
	}
	return err
}

func brakZamiastPustego(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrBrak
	}
	return err
}
