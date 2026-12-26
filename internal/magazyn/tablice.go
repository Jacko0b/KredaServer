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
	Uzyto     time.Time // kiedy ta osoba ostatnio jej używała, czas zerowy, gdy jeszcze nie była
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
		if _, err := tx.ExecContext(ctx, "INSERT INTO tablice (id) VALUES (?)", id); err != nil {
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
	return zbierz(ctx, m.odczyt, odczytajCzlonka, `
		SELECT konta.id, nick, rola FROM czlonkowie JOIN konta ON konta.id = czlonkowie.konto
		WHERE tablica = ?
		ORDER BY rola = ? DESC, czlonkowie.rowid`, tablica, Wlasciciel)
}

func odczytajCzlonka(wiersz *sql.Rows) (c CzlonekTablicy, err error) {
	err = wiersz.Scan(&c.Konto, &c.Nick, &c.Rola)
	return c, err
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
		"SELECT rola FROM czlonkowie WHERE tablica = ? AND konto = ?", tablica, konto).Scan(&rola)
	return rola, brakZamiastPustego(err)
}

// NazwaTablicy zwraca ErrBrak, gdy tablicy nie ma.
func (m *Magazyn) NazwaTablicy(ctx context.Context, tablica uuid.UUID) (string, error) {
	var nazwa string
	err := m.odczyt.QueryRowContext(ctx, "SELECT nazwa FROM tablice WHERE id = ?", tablica).Scan(&nazwa)
	return nazwa, brakZamiastPustego(err)
}

// ZmienNazwe zapisuje nową nazwę tylko wtedy, gdy w chwili zapisu sesja o tym skrócie, używana po podanej chwili,
// należy do członka tablicy. Inaczej zwraca ErrBrak.
func (m *Magazyn) ZmienNazwe(ctx context.Context, tablica uuid.UUID, nazwa string, sesja []byte, uzytaPo time.Time) error {
	wynik, err := m.zapis.ExecContext(ctx, `
		UPDATE tablice SET nazwa = ?
		WHERE id = ? AND EXISTS (
			SELECT 1 FROM czlonkowie JOIN sesje ON sesje.konto = czlonkowie.konto
			WHERE czlonkowie.tablica = tablice.id AND sesje.skrot = ? AND sesje.uzyto > ?)`,
		nazwa, tablica, sesja, uzytaPo.Unix())
	return zmieniono(wynik, err, ErrBrak)
}

// ZapiszOdwiedziny odnotowuje, że osoba używała tablicy w podanej chwili. Wcześniejsza chwila niż zapisana nic nie
// zmienia, a osoba, która nie jest członkiem, nie dostaje wpisu.
func (m *Magazyn) ZapiszOdwiedziny(ctx context.Context, tablica uuid.UUID, konto int64, kiedy time.Time) error {
	// Bez REPLACE, bo skasowałby pozostałe kolumny wiersza.
	_, err := m.zapis.ExecContext(ctx, `
		INSERT INTO odwiedziny (tablica, konto, uzyto)
		SELECT tablica, konto, ? FROM czlonkowie WHERE tablica = ? AND konto = ?
		ON CONFLICT (tablica, konto) DO UPDATE SET uzyto = max(uzyto, excluded.uzyto)`,
		kiedy.UnixMilli(), tablica, konto)
	return err
}

// TabliceOsoby zwraca tablice, których ta osoba jest członkiem, od ostatnio przez nią używanej. Ta, na której jeszcze
// nie była, liczy się od swojego utworzenia.
func (m *Magazyn) TabliceOsoby(ctx context.Context, konto int64) ([]Tablica, error) {
	return zbierz(ctx, m.odczyt, odczytajTablice, `
		SELECT tablice.id, nazwa, rola, utworzono, uzyto
		FROM czlonkowie
		JOIN tablice ON tablice.id = czlonkowie.tablica
		LEFT JOIN odwiedziny ON odwiedziny.tablica = czlonkowie.tablica AND odwiedziny.konto = czlonkowie.konto
		WHERE czlonkowie.konto = ?
		ORDER BY coalesce(uzyto, utworzono * 1000) DESC, tablice.rowid DESC`, konto)
}

func odczytajTablice(wiersz *sql.Rows) (t Tablica, err error) {
	var utworzono int64
	var uzyto sql.NullInt64
	err = wiersz.Scan(&t.ID, &t.Nazwa, &t.Rola, &utworzono, &uzyto)
	t.Utworzono = time.Unix(utworzono, 0).UTC()
	if uzyto.Valid {
		t.Uzyto = time.UnixMilli(uzyto.Int64).UTC()
	}
	return t, err
}
