// Wpisy o plikach obrazów: na której tablicy leży który plik, z jakiego powstał oryginału i ile zajmują razem. Same pliki
// trzyma pakiet obrazy.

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

	// Plik o podanym skrócie ma pierwszeństwo przed powiązanym z oryginałem. CROSS JOIN zaczyna od tablic tej osoby, więc
	// czas odpowiedzi nie zależy od tego, czy plik leży na cudzych.
	plikOsoby = `
		SELECT skrot, typ, bajty FROM czlonkowie CROSS JOIN pliki ON pliki.tablica = czlonkowie.tablica
		WHERE konto = ?1 AND skrot IN (?2, (SELECT skrot FROM oryginaly WHERE konto = ?1 AND oryginal = ?3))
		ORDER BY skrot = ?2 DESC LIMIT 1`
)

// DodajPlik zapisuje, że obraz jest na tablicy. Powtórzone nic nie zmienia.
func (m *Magazyn) DodajPlik(ctx context.Context, tablica uuid.UUID, p Plik) error {
	return wTransakcji(ctx, m.zapis, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, doliczMiejsce, p.Bajty, p.Skrot); err != nil {
			return err
		}
		return wstawPlik(ctx, tx, tablica, p)
	})
}

func wstawPlik(ctx context.Context, tx *sql.Tx, tablica uuid.UUID, p Plik) error {
	_, err := tx.ExecContext(ctx,
		"INSERT INTO pliki (skrot, tablica, typ, bajty) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING",
		p.Skrot, tablica, p.Typ, p.Bajty)
	return err
}

// UzyjPliku dodaje na tablicę plik, który leży już na którejś z tablic tej osoby, i zwraca jego skrót. Gdy nie ma tam pliku
// o podanym skrócie, bierze ten, który ta sama osoba powiązała wcześniej z oryginałem. Znaleziony plik wiąże z oryginałem,
// chyba że ten jest pusty. Bez dostępu do pliku zwraca ErrBrak, także wtedy, gdy plik jest na cudzej tablicy.
func (m *Magazyn) UzyjPliku(ctx context.Context, tablica uuid.UUID, konto int64, skrot, oryginal string) (string, error) {
	var p Plik
	err := wTransakcji(ctx, m.zapis, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, plikOsoby, konto, skrot, oryginal).Scan(&p.Skrot, &p.Typ, &p.Bajty)
		if err != nil {
			return brakZamiastPustego(err)
		}
		if err := wstawPlik(ctx, tx, tablica, p); err != nil || oryginal == "" {
			return err
		}
		// REPLACE, bo plik i oryginał mogą być już w dwóch różnych powiązaniach, a zostaje tylko nowe.
		_, err = tx.ExecContext(ctx,
			"INSERT OR REPLACE INTO oryginaly (konto, oryginal, skrot) VALUES (?, ?, ?)", konto, oryginal, p.Skrot)
		return err
	})
	return p.Skrot, err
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
