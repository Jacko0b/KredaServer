// Sprzątanie śladów po elementach i usuniętych elementów, które są starsze niż czasSladow. Kasuje porcjami, w transakcji
// zapisującego.

package magazyn

import (
	"context"
	"database/sql"
	"time"
)

// czasSladow to czas, przez który pamiętamy ślady odejść i usunięte elementy.
const czasSladow = 7 * 24 * time.Hour

// Bez INDEXED BY SQLite wybiera klucz główny i przegląda wszystkie wpisy całej bazy.
const (
	// Pełna kolejność sprawia, że oba polecenia niżej wybierają te same ślady, także przy równym czasie odejścia.
	porcjaStarychSladow = `
		SELECT tablica, kawalek, element, wersja FROM kawalki INDEXED BY kawalki_slady
		WHERE odszedl < ? ORDER BY odszedl, tablica, kawalek, element LIMIT ?`
	przesunPoczatekSladow = `
		UPDATE tablice SET slady_od = max(slady_od, stare.wersja)
		FROM (SELECT tablica, max(wersja) AS wersja FROM (` + porcjaStarychSladow + `) GROUP BY tablica) AS stare
		WHERE tablice.id = stare.tablica`
	skasujSlady = `
		DELETE FROM kawalki WHERE (tablica, kawalek, element) IN (
			SELECT tablica, kawalek, element FROM (` + porcjaStarychSladow + `))`

	porcjaUsunietych = `
		SELECT tablica, element FROM usuniete INDEXED BY usuniete_kiedy
		WHERE kiedy < ? ORDER BY kiedy, tablica, element LIMIT ?`
	// CROSS JOIN ustala kolejność. Bez niego SQLite przegląda całą tabelę elementów.
	skasujElementy = `
		DELETE FROM elementy WHERE rowid IN (
			SELECT e.rowid FROM (` + porcjaUsunietych + `) AS dawne
			CROSS JOIN elementy AS e ON e.tablica = dawne.tablica AND e.id = dawne.element)`
	skasujUsuniete = "DELETE FROM usuniete WHERE (tablica, element) IN (" + porcjaUsunietych + ")"
)

// usunStareSlady kasuje najwyżej maksWpisow najstarszych śladów starszych niż czasSladow i zapamiętuje, od której wersji
// różnice są nadal pełne. Zwraca liczbę skasowanych, a resztę zostawia następnym transakcjom.
func usunStareSlady(ctx context.Context, tx *sql.Tx, teraz time.Time) (int, error) {
	granica := teraz.Add(-czasSladow).Unix()
	if _, err := tx.ExecContext(ctx, przesunPoczatekSladow, granica, maksWpisow); err != nil {
		return 0, err
	}
	return ileZmienionych(tx.ExecContext(ctx, skasujSlady, granica, maksWpisow))
}

// skasujDawnoUsuniete kasuje na stałe najwyżej maksWpisow najdawniej usuniętych elementów, których nie da się już
// przywrócić. Zwraca ich liczbę, a resztę zostawia następnym transakcjom.
func skasujDawnoUsuniete(ctx context.Context, tx *sql.Tx, teraz time.Time) (int, error) {
	granica := teraz.Add(-czasSladow).Unix()
	if _, err := tx.ExecContext(ctx, skasujElementy, granica, maksWpisow); err != nil {
		return 0, err
	}
	return ileZmienionych(tx.ExecContext(ctx, skasujUsuniete, granica, maksWpisow))
}
