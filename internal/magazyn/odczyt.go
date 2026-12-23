// Odczyt kawałka: cały albo tylko to, co zmieniło się od podanej wersji tablicy.

package magazyn

import (
	"context"
	"database/sql"
	"fmt"
	"uuid"
)

// Odczyt to stan kawałka albo różnice. Przy OdNowa w Elementy jest cały kawałek i zastępuje to, co czytający miał.
// Bez OdNowa czytający najpierw usuwa Usuniete, a potem wstawia Elementy. Ten sam element może być w obu,
// gdy zaczął albo przestał ładować się zawsze.
type Odczyt struct {
	Wersja   int64 // wersja tablicy, od której prosić o następne różnice
	OdNowa   bool
	Elementy []Element
	Usuniete []uuid.UUID
}

// CzytajKawalek zwraca różnice od podanej wersji. Zero oznacza prośbę o cały kawałek.
// Element, który ładuje się zawsze, jest w odczycie każdego kawałka, więc kto wysyła komuś kilka kawałków naraz,
// powinien pominąć powtórki.
func (m *Magazyn) CzytajKawalek(ctx context.Context, tablica uuid.UUID, k Kawalek, od int64) (Odczyt, error) {
	// Transakcja sprawia, że wersja i elementy pochodzą z tej samej chwili.
	tx, err := m.odczyt.BeginTx(ctx, nil)
	if err != nil {
		return Odczyt{}, err
	}
	defer func() { _ = tx.Rollback() }() // odczyt nie ma czego zatwierdzać

	var o Odczyt
	var sladyOd int64
	err = tx.QueryRowContext(ctx, "SELECT wersja, slady_od FROM tablice WHERE id = ?", tablica).Scan(&o.Wersja, &sladyOd)
	if err != nil {
		return Odczyt{}, fmt.Errorf("tablica %s: %w", tablica, err)
	}
	// Wersja z przyszłości zdarza się po przywróceniu bazy ze starszej kopii.
	o.OdNowa = od == 0 || od < sladyOd || od > o.Wersja
	if o.OdNowa {
		o.Elementy, err = zmienioneElementy(ctx, tx, tablica, k, 0)
		return o, err
	}
	if o.Elementy, err = zmienioneElementy(ctx, tx, tablica, k, od); err != nil {
		return Odczyt{}, err
	}
	o.Usuniete, err = slady(ctx, tx, tablica, k, od)
	return o, err
}

func zmienioneElementy(ctx context.Context, tx *sql.Tx, tablica uuid.UUID, k Kawalek, od int64) ([]Element, error) {
	wiersze, err := tx.QueryContext(ctx, `
		SELECT e.id, e.rodzaj, e.x0, e.y0, e.x1, e.y1, e.kolejnosc, e.autor, e.wersja, e.wyglad
		FROM kawalki k JOIN elementy e ON e.tablica = k.tablica AND e.id = k.element
		WHERE k.tablica = ? AND k.kawalek IN (?, ?) AND k.wersja > ? AND k.odszedl IS NULL`,
		tablica, k.String(), wszystkieKawalki, od)
	if err != nil {
		return nil, err
	}
	defer func() { _ = wiersze.Close() }()
	var elementy []Element
	for wiersze.Next() {
		var e Element
		err := wiersze.Scan(&e.ID, &e.Rodzaj, &e.Obrys.X0, &e.Obrys.Y0, &e.Obrys.X1, &e.Obrys.Y1,
			&e.Kolejnosc, &e.Autor, &e.Wersja, (*[]byte)(&e.Wyglad))
		if err != nil {
			return nil, err
		}
		elementy = append(elementy, e)
	}
	return elementy, wiersze.Err()
}

// slady zwraca elementy, które od podanej wersji odeszły z kawałka albo zostały usunięte.
func slady(ctx context.Context, tx *sql.Tx, tablica uuid.UUID, k Kawalek, od int64) ([]uuid.UUID, error) {
	wiersze, err := tx.QueryContext(ctx, `
		SELECT DISTINCT element FROM kawalki
		WHERE tablica = ? AND kawalek IN (?, ?) AND wersja > ? AND odszedl IS NOT NULL`,
		tablica, k.String(), wszystkieKawalki, od)
	if err != nil {
		return nil, err
	}
	defer func() { _ = wiersze.Close() }()
	var ids []uuid.UUID
	for wiersze.Next() {
		var id uuid.UUID
		if err := wiersze.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, wiersze.Err()
}
