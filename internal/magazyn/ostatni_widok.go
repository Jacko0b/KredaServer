// Ostatni widok osoby na tablicy, zapisany w jej odwiedzinach.

package magazyn

import (
	"context"
	"time"
	"uuid"
)

// OstatniWidok mówi, gdzie osoba zostawiła tablicę.
type OstatniWidok struct {
	X, Y         int64 // środek widoku w dziesiątych częściach jednostki
	Przyblizenie float64
	Kiedy        time.Time // ostatnie działanie osoby w karcie, z której jest widok
}

// ZapiszOstatniWidok zastępuje zapamiętany widok, chyba że pochodzi on z późniejszego działania. Osoba, która nie jest
// członkiem, nie dostaje wpisu. Czas użycia tablicy zmienia tylko ZapiszOdwiedziny, a tu powstaje razem z nowym wpisem.
func (m *Magazyn) ZapiszOstatniWidok(ctx context.Context, tablica uuid.UUID, konto int64, w OstatniWidok) error {
	_, err := m.zapis.ExecContext(ctx, `
		INSERT INTO odwiedziny (tablica, konto, uzyto, widok_x, widok_y, widok_przyblizenie, widok_z)
		SELECT tablica, konto, ?, ?, ?, ?, ? FROM czlonkowie WHERE tablica = ? AND konto = ?
		ON CONFLICT (tablica, konto) DO UPDATE SET widok_x = excluded.widok_x, widok_y = excluded.widok_y,
			widok_przyblizenie = excluded.widok_przyblizenie, widok_z = excluded.widok_z
		WHERE excluded.widok_z >= coalesce(widok_z, 0)`,
		w.Kiedy.UnixMilli(), w.X, w.Y, w.Przyblizenie, w.Kiedy.UnixMilli(), tablica, konto)
	return err
}

// OstatniWidok zwraca ErrBrak, gdy tej osoby na tej tablicy jeszcze żaden widok nie jest zapamiętany.
func (m *Magazyn) OstatniWidok(ctx context.Context, tablica uuid.UUID, konto int64) (OstatniWidok, error) {
	var w OstatniWidok
	var kiedy int64
	err := m.odczyt.QueryRowContext(ctx, `
		SELECT widok_x, widok_y, widok_przyblizenie, widok_z FROM odwiedziny
		WHERE tablica = ? AND konto = ? AND widok_z IS NOT NULL`, tablica, konto).
		Scan(&w.X, &w.Y, &w.Przyblizenie, &kiedy)
	w.Kiedy = time.UnixMilli(kiedy)
	return w, brakZamiastPustego(err)
}
