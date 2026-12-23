// Zapis i odczyt zaproszeń oraz wejście z nich na tablicę. Magazyn zna tylko skróty kluczy.
// Zaproszenie zużyte, wygasłe, cofnięte i zmyślone daje zawsze ten sam ErrBrak.

package magazyn

import (
	"context"
	"database/sql"
	"errors"
	"time"
	"uuid"
)

// Tyle wygasłych zaproszeń kasuje najwyżej jedno tworzenie nowego. Ubywa ich więc szybciej, niż przybywa,
// a zapisy rysunków nie czekają na sprzątanie dużej zaległości.
const porcjaWygaslych = 100

// Zaproszenie wpuszcza na tablicę tyle osób, ile ma wolnych miejsc.
type Zaproszenie struct {
	ID      int64
	Miejsca int
	Wolne   int
	Wygasa  time.Time
}

// DodajZaproszenie zapisuje nowe zaproszenie i zwraca jego identyfikator.
func (m *Magazyn) DodajZaproszenie(ctx context.Context, tablica uuid.UUID, skrot []byte, miejsca int, teraz, wygasa time.Time) (int64, error) {
	var id int64
	err := wTransakcji(ctx, m.zapis, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			DELETE FROM zaproszenia WHERE id IN (
				SELECT id FROM zaproszenia WHERE wygasa <= ? ORDER BY wygasa LIMIT ?)`,
			teraz.Unix(), porcjaWygaslych)
		if err != nil {
			return err
		}
		return tx.QueryRowContext(ctx,
			"INSERT INTO zaproszenia (tablica, skrot, miejsca, wolne, wygasa) VALUES (?, ?, ?, ?, ?) RETURNING id",
			tablica, skrot, miejsca, miejsca, wygasa.Unix()).Scan(&id)
	})
	return id, err
}

// CzynneZaproszenia zwraca od najnowszego te, przez które można jeszcze wejść.
func (m *Magazyn) CzynneZaproszenia(ctx context.Context, tablica uuid.UUID, teraz time.Time) ([]Zaproszenie, error) {
	wiersze, err := m.odczyt.QueryContext(ctx, `
		SELECT id, miejsca, wolne, wygasa FROM zaproszenia
		WHERE tablica = ? AND wolne > 0 AND wygasa > ?
		ORDER BY id DESC`, tablica, teraz.Unix())
	if err != nil {
		return nil, err
	}
	defer func() { _ = wiersze.Close() }() // błąd odczytu zwraca Err

	var zaproszenia []Zaproszenie
	for wiersze.Next() {
		var z Zaproszenie
		var wygasa int64
		if err := wiersze.Scan(&z.ID, &z.Miejsca, &z.Wolne, &wygasa); err != nil {
			return nil, err
		}
		z.Wygasa = time.Unix(wygasa, 0).UTC()
		zaproszenia = append(zaproszenia, z)
	}
	return zaproszenia, wiersze.Err()
}

// UsunZaproszenie kasuje zaproszenie tej tablicy. Gdy go nie ma, nic nie robi.
func (m *Magazyn) UsunZaproszenie(ctx context.Context, tablica uuid.UUID, id int64) error {
	_, err := m.zapis.ExecContext(ctx, "DELETE FROM zaproszenia WHERE tablica = ? AND id = ?", tablica, id)
	return err
}

// SprawdzZaproszenie zwraca ErrBrak, gdy nie da się przez nie wejść. Miejsca nie zajmuje.
func (m *Magazyn) SprawdzZaproszenie(ctx context.Context, skrot []byte, teraz time.Time) error {
	var id int64
	err := m.odczyt.QueryRowContext(ctx,
		"SELECT id FROM zaproszenia WHERE skrot = ? AND wolne > 0 AND wygasa > ?", skrot, teraz.Unix()).Scan(&id)
	return brakZamiastPustego(err)
}

// Dolacz wpuszcza osobę na tablicę z zaproszenia i zwraca identyfikator tablicy. Kto już na niej jest, nie zajmuje
// miejsca, więc osoba, do której nie dotarła odpowiedź, może spróbować ponownie.
func (m *Magazyn) Dolacz(ctx context.Context, skrot []byte, konto int64, teraz time.Time) (uuid.UUID, error) {
	var tablica uuid.UUID
	err := wTransakcji(ctx, m.zapis, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `
			SELECT tablica FROM zaproszenia JOIN czlonkowie USING (tablica)
			WHERE skrot = ? AND wygasa > ? AND konto = ?`, skrot, teraz.Unix(), konto).Scan(&tablica)
		if !errors.Is(err, sql.ErrNoRows) {
			return err // już jest na tablicy albo baza zwróciła błąd
		}
		if tablica, err = zajmijMiejsce(ctx, tx, skrot, teraz); err != nil {
			return err
		}
		return wstawCzlonka(ctx, tx, tablica, konto, Czlonek)
	})
	return tablica, err
}

// DodajKontoZZaproszenia zakłada konto i wpuszcza je na tablicę: jedno i drugie albo nic. Zaproszenie rozstrzyga
// przed nickiem, więc bez ważnego nie dowie się nikt, czy nick jest zajęty.
func (m *Magazyn) DodajKontoZZaproszenia(ctx context.Context, skrot []byte, nick, nickMaly string, haslo []byte, teraz time.Time) (Konto, uuid.UUID, error) {
	konto := Konto{Nick: nick, Haslo: haslo}
	var tablica uuid.UUID
	err := wTransakcji(ctx, m.zapis, func(tx *sql.Tx) (err error) {
		if tablica, err = zajmijMiejsce(ctx, tx, skrot, teraz); err != nil {
			return err
		}
		if konto.ID, err = wstawKonto(ctx, tx, nick, nickMaly, haslo); err != nil {
			return err
		}
		return wstawCzlonka(ctx, tx, tablica, konto.ID, Czlonek)
	})
	return konto, tablica, err
}

func zajmijMiejsce(ctx context.Context, tx *sql.Tx, skrot []byte, teraz time.Time) (uuid.UUID, error) {
	var tablica uuid.UUID
	err := tx.QueryRowContext(ctx, `
		UPDATE zaproszenia SET wolne = wolne - 1
		WHERE skrot = ? AND wolne > 0 AND wygasa > ?
		RETURNING tablica`, skrot, teraz.Unix()).Scan(&tablica)
	return tablica, brakZamiastPustego(err)
}
