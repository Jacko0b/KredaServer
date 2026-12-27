// Kolejność elementów: wydawanie miejsc nad i pod wszystkimi, przenoszenie tam elementów i cofanie tego.

package magazyn

import (
	"context"
	"database/sql"
	"errors"
	"uuid"
)

// Polecenia, które wydają następne wolne miejsce. Wydanego nikt inny już nie dostanie, więc kolejność nie ma remisów.
const (
	nadWszystkimi = "UPDATE tablice SET najwyzsza = najwyzsza + 1 WHERE id = ? RETURNING najwyzsza"
	podWszystkimi = "UPDATE tablice SET najnizsza = najnizsza - 1 WHERE id = ? RETURNING najnizsza"
)

func (z *zapisListy) noweMiejsce(ctx context.Context, polecenie string) (kolejnosc int64, err error) {
	err = z.tx.QueryRowContext(ctx, polecenie, z.tablica).Scan(&kolejnosc)
	return kolejnosc, err
}

// przeniesNaSkraj kładzie element nad wszystkimi (NaWierzch) albo pod wszystkimi (PodSpod).
func (z *zapisListy) przeniesNaSkraj(ctx context.Context, id uuid.UUID, operacja Operacja) error {
	polecenie := nadWszystkimi
	if operacja == PodSpod {
		polecenie = podWszystkimi
	}
	kolejnosc, err := z.noweMiejsce(ctx, polecenie)
	if err != nil {
		return err
	}
	return z.ustawKolejnosc(ctx, id, kolejnosc)
}

// cofnijKolejnosc oddaje elementowi miejsce sprzed podanej listy. Gdy lista go nie zmieniła albo było to dawniej niż
// czasSladow, element zostaje tam, gdzie jest.
func (z *zapisListy) cofnijKolejnosc(ctx context.Context, id, lista uuid.UUID) error {
	var kolejnosc int64
	err := z.tx.QueryRowContext(ctx, "SELECT kolejnosc FROM dawne_kolejnosci WHERE tablica = ? AND lista = ? AND element = ?",
		z.tablica, lista, id).Scan(&kolejnosc)
	if errors.Is(err, sql.ErrNoRows) {
		z.pomin()
		return nil
	}
	if err != nil {
		return err
	}
	return z.ustawKolejnosc(ctx, id, kolejnosc)
}

// ustawKolejnosc zapamiętuje dotychczasowe miejsce elementu, żeby dało się cofnąć także tę listę.
func (z *zapisListy) ustawKolejnosc(ctx context.Context, id uuid.UUID, kolejnosc int64) error {
	// Gdy lista zmienia ten sam element kilka razy, liczy się miejsce sprzed całej listy, czyli pierwsze.
	_, err := z.tx.ExecContext(ctx, `
		INSERT INTO dawne_kolejnosci (tablica, lista, element, kolejnosc, kiedy)
		SELECT tablica, ?, id, kolejnosc, ? FROM elementy WHERE tablica = ? AND id = ?`+nieUsuniety+`
		ON CONFLICT DO NOTHING`, z.lista, z.teraz, z.tablica, id)
	if err != nil {
		return err
	}
	return z.przestaw(ctx, id, "UPDATE elementy SET kolejnosc = ?, wersja = ? WHERE tablica = ? AND id = ?"+nieUsuniety,
		kolejnosc, z.wersja, z.tablica, id)
}
