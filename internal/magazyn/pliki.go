// Wpisy o plikach obrazów: na której tablicy leży który plik i ile zajmują razem. Same pliki trzyma pakiet obrazy.

package magazyn

import (
	"context"
	"database/sql"
	"errors"
	"uuid"
)

// ErrBrakObrazu odrzuca listę z obrazem, którego nikt nie dodał na tej tablicy.
var ErrBrakObrazu = errors.New("tego obrazu nie dodano na tej tablicy")

// Plik opisuje obraz. Typ i rozmiar wynikają z treści, a więc i ze skrótu.
type Plik struct {
	Skrot string // SHA-256 treści, małymi literami szesnastkowo
	Typ   string // np. "image/png"
	Bajty int64
}

const (
	// Mały plik liczy się jak 4 KB, bo tyle zajmuje na dysku najmniejszy blok, a bez tego miliony małych plików nie
	// przekroczyłyby limitu. Plik, który jest już na innej tablicy, nie zajmuje nowego miejsca.
	doliczMiejsce = `
		UPDATE miejsce_plikow SET bajty = bajty + max(?, 4096)
		WHERE NOT EXISTS (SELECT 1 FROM pliki WHERE skrot = ?)`
	zajeteMiejsce = "SELECT bajty FROM miejsce_plikow"
)

// DodajPlik zapisuje, że obraz jest na tablicy. Powtórzone nic nie zmienia.
func (m *Magazyn) DodajPlik(ctx context.Context, tablica uuid.UUID, p Plik) error {
	return wTransakcji(ctx, m.zapis, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, doliczMiejsce, p.Bajty, p.Skrot); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			"INSERT INTO pliki (skrot, tablica, typ, bajty) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING",
			p.Skrot, tablica, p.Typ, p.Bajty)
		return err
	})
}

// TypPliku zwraca ErrBrak, gdy obrazu nie ma na tej tablicy, także wtedy, gdy jest na innej.
func (m *Magazyn) TypPliku(ctx context.Context, tablica uuid.UUID, skrot string) (string, error) {
	var typ string
	err := m.odczyt.QueryRowContext(ctx,
		"SELECT typ FROM pliki WHERE skrot = ? AND tablica = ?", skrot, tablica).Scan(&typ)
	return typ, brakZamiastPustego(err)
}

// PlikPotrzebny mówi, czy obraz jest na którejkolwiek tablicy.
func (m *Magazyn) PlikPotrzebny(ctx context.Context, skrot string) (bool, error) {
	var potrzebny bool
	err := m.odczyt.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pliki WHERE skrot = ?)", skrot).Scan(&potrzebny)
	return potrzebny, err
}

// MiejscePlikow zwraca, ile bajtów zajmują razem wszystkie obrazy.
func (m *Magazyn) MiejscePlikow(ctx context.Context) (int64, error) {
	var bajty int64
	err := m.odczyt.QueryRowContext(ctx, zajeteMiejsce).Scan(&bajty)
	return bajty, err
}

// sprawdzObraz pilnuje, żeby sama znajomość skrótu nie wystarczyła do pokazania obrazu.
func (z *zapisListy) sprawdzObraz(ctx context.Context, e Element) error {
	if e.Obraz == "" {
		return nil
	}
	var jest bool
	err := z.tx.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM pliki WHERE skrot = ? AND tablica = ?)", e.Obraz, z.tablica).Scan(&jest)
	if err == nil && !jest {
		return ErrBrakObrazu
	}
	return err
}
