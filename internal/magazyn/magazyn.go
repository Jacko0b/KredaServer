// Package magazyn trzyma dane Kredy w jednym pliku SQLite. To jedyne miejsce z SQL.
package magazyn

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3" // sterownik "sqlite3" dla database/sql
)

// Magazyn ma dwa połączenia z tym samym plikiem. SQLite przyjmuje jeden zapis naraz, więc zapisy czekają
// w kolejce do swojego połączenia, a w trybie WAL nie wstrzymują odczytów.
type Magazyn struct {
	zapis      *sql.DB
	odczyt     *sql.DB
	zapisujacy *zapisujacy
}

// Pamięć podręczna bazy, razem 8 MB. Wartość ujemna to KiB. Kawałki czyta tylko połączenie do odczytu, więc ma większą.
const (
	buforZapisu  = "-2048"
	buforOdczytu = "-6144"
)

// Otworz tworzy brakujący folder danych, otwiera w nim kreda.db i wykonuje brakujące migracje.
func Otworz(ctx context.Context, folder string) (*Magazyn, error) {
	// Kilka programów może wystartować naraz, a SQLite nie zawsze czeka, gdy nowy plik przechodzi w tryb WAL.
	blokada, err := zajmijFolder(folder)
	if err != nil {
		return nil, fmt.Errorf("folder danych: %w", err)
	}
	defer func() { _ = blokada.Close() }()

	plik, err := filepath.Abs(filepath.Join(folder, "kreda.db"))
	if err != nil {
		return nil, fmt.Errorf("folder danych: %w", err)
	}
	zapis, err := polacz(plik, url.Values{"_txlock": {"immediate"}, "_cache_size": {buforZapisu}})
	if err != nil {
		return nil, err
	}
	if err := migruj(ctx, zapis); err != nil {
		return nil, errors.Join(fmt.Errorf("migracje: %w", err), zapis.Close())
	}
	odczyt, err := polacz(plik, url.Values{"_query_only": {"true"}, "_cache_size": {buforOdczytu}})
	if err != nil {
		return nil, errors.Join(err, zapis.Close())
	}
	return &Magazyn{zapis: zapis, odczyt: odczyt, zapisujacy: nowyZapisujacy(zapis)}, nil
}

// polacz przygotowuje jedno połączenie. Ustawienia są w adresie, więc dostaje je też połączenie otwarte ponownie.
func polacz(plik string, ustawienia url.Values) (*sql.DB, error) {
	ustawienia.Set("_journal_mode", "WAL")
	ustawienia.Set("_foreign_keys", "true")
	ustawienia.Set("_busy_timeout", "5000") // ms, gdy z pliku korzysta też inny proces
	adres := url.URL{Scheme: "file", Path: plik, RawQuery: ustawienia.Encode()}
	baza, err := sql.Open("sqlite3", adres.String())
	if err != nil {
		return nil, fmt.Errorf("otwarcie bazy: %w", err)
	}
	baza.SetMaxOpenConns(1)
	return baza, nil
}

// Zamknij czeka na trwające zapisy i kończy pracę z bazą. Połączenie do zapisu zamyka się ostatnie, bo wtedy SQLite
// przenosi dziennik WAL do kreda.db.
func (m *Magazyn) Zamknij() error {
	m.zapisujacy.zamknij()
	return errors.Join(m.odczyt.Close(), m.zapis.Close())
}

// Sprawdz zwraca błąd, gdy z bazy nie da się czytać.
func (m *Magazyn) Sprawdz(ctx context.Context) error {
	var ile int
	return m.odczyt.QueryRowContext(ctx, "SELECT count(*) FROM migracje").Scan(&ile)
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
