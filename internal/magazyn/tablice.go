// Zapis i odczyt tablic oraz ich członków.

package magazyn

import (
	"context"
	"database/sql"
	"time"
	"uuid"
)

// Rola mówi, kim dana osoba jest na tablicy.
type Rola string

// Właścicielem jest osoba, która utworzyła tablicę, a członkiem ta, która weszła z zaproszenia.
const (
	Wlasciciel Rola = "wlasciciel"
	Czlonek    Rola = "czlonek"
)

// Tablica z punktu widzenia jednego z jej członków.
type Tablica struct {
	ID        uuid.UUID
	Nazwa     string
	Rola      Rola // rola osoby, która pyta
	Utworzono time.Time
}

// CzlonekTablicy to osoba, która może wejść na tablicę.
type CzlonekTablicy struct {
	Konto int64
	Nick  string
	Rola  Rola
}

// DodajTablice zapisuje nową, pustą tablicę razem z jej właścicielem.
func (m *Magazyn) DodajTablice(ctx context.Context, id uuid.UUID, wlasciciel int64) error {
	return wTransakcji(ctx, m.zapis, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "INSERT INTO tablice (id) VALUES (?)", id.String()); err != nil {
			return err
		}
		return wstawCzlonka(ctx, tx, id, wlasciciel, Wlasciciel)
	})
}

func wstawCzlonka(ctx context.Context, tx *sql.Tx, tablica uuid.UUID, konto int64, rola Rola) error {
	_, err := tx.ExecContext(ctx,
		"INSERT INTO czlonkowie (tablica, konto, rola) VALUES (?, ?, ?)", tablica, konto, rola)
	return err
}

// CzlonkowieTablicy zwraca najpierw właściciela, a potem pozostałych w kolejności dołączania.
func (m *Magazyn) CzlonkowieTablicy(ctx context.Context, tablica uuid.UUID) ([]CzlonekTablicy, error) {
	wiersze, err := m.odczyt.QueryContext(ctx, `
		SELECT konta.id, nick, rola FROM czlonkowie JOIN konta ON konta.id = czlonkowie.konto
		WHERE tablica = ?
		ORDER BY rola = ? DESC, czlonkowie.rowid`, tablica, Wlasciciel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = wiersze.Close() }() // błąd odczytu zwraca Err

	var czlonkowie []CzlonekTablicy
	for wiersze.Next() {
		var c CzlonekTablicy
		if err := wiersze.Scan(&c.Konto, &c.Nick, &c.Rola); err != nil {
			return nil, err
		}
		czlonkowie = append(czlonkowie, c)
	}
	return czlonkowie, wiersze.Err()
}

// UsunCzlonka zabiera osobie dostęp do tablicy. Właściciela nie usuwa, a gdy osoby na niej nie ma, nic nie robi.
func (m *Magazyn) UsunCzlonka(ctx context.Context, tablica uuid.UUID, konto int64) error {
	_, err := m.zapis.ExecContext(ctx,
		"DELETE FROM czlonkowie WHERE tablica = ? AND konto = ? AND rola = ?", tablica, konto, Czlonek)
	return err
}

// RolaNaTablicy zwraca ErrBrak tak samo dla obcej osoby i dla tablicy, której nie ma.
func (m *Magazyn) RolaNaTablicy(ctx context.Context, tablica uuid.UUID, konto int64) (Rola, error) {
	var rola Rola
	err := m.odczyt.QueryRowContext(ctx,
		"SELECT rola FROM czlonkowie WHERE tablica = ? AND konto = ?", tablica.String(), konto).Scan(&rola)
	return rola, brakZamiastPustego(err)
}

// NazwaTablicy zwraca ErrBrak, gdy tablicy nie ma.
func (m *Magazyn) NazwaTablicy(ctx context.Context, tablica uuid.UUID) (string, error) {
	var nazwa string
	err := m.odczyt.QueryRowContext(ctx, "SELECT nazwa FROM tablice WHERE id = ?", tablica.String()).Scan(&nazwa)
	return nazwa, brakZamiastPustego(err)
}

// TabliceOsoby zwraca tablice, których ta osoba jest członkiem, od najnowszej.
func (m *Magazyn) TabliceOsoby(ctx context.Context, konto int64) ([]Tablica, error) {
	wiersze, err := m.odczyt.QueryContext(ctx, `
		SELECT tablice.id, nazwa, rola, utworzono
		FROM czlonkowie JOIN tablice ON tablice.id = czlonkowie.tablica
		WHERE konto = ?
		ORDER BY utworzono DESC, tablice.rowid DESC`, konto)
	if err != nil {
		return nil, err
	}
	defer func() { _ = wiersze.Close() }() // błąd odczytu zwraca Err

	tablice := []Tablica{}
	for wiersze.Next() {
		var t Tablica
		var id string
		var utworzono int64
		if err := wiersze.Scan(&id, &t.Nazwa, &t.Rola, &utworzono); err != nil {
			return nil, err
		}
		if t.ID, err = uuid.Parse(id); err != nil {
			return nil, err
		}
		t.Utworzono = time.Unix(utworzono, 0).UTC()
		tablice = append(tablice, t)
	}
	return tablice, wiersze.Err()
}
