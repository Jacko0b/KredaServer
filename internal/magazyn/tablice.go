// Zapis i odczyt tablic.

package magazyn

import (
	"context"
	"uuid"
)

// DodajTablice zapisuje nową, pustą tablicę.
func (m *Magazyn) DodajTablice(ctx context.Context, id uuid.UUID) error {
	_, err := m.zapis.ExecContext(ctx, "INSERT INTO tablice (id) VALUES (?)", id.String())
	return err
}

// TablicaIstnieje mówi, czy tablica jest w bazie.
func (m *Magazyn) TablicaIstnieje(ctx context.Context, id uuid.UUID) (bool, error) {
	var istnieje bool
	err := m.odczyt.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM tablice WHERE id = ?)", id.String()).Scan(&istnieje)
	return istnieje, err
}
