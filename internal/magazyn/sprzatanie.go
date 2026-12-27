// Sprzątanie śladów po elementach, usuniętych elementów z ich przypięciami i dawnych kolejności, które są starsze niż
// czasSladow. Kasuje porcjami, w transakcji zapisującego.

package magazyn

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// czasSladow to czas, przez który pamiętamy ślady odejść, usunięte elementy i dawne kolejności.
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
	przypieciaDawnych = `
		DELETE FROM przypiecia WHERE rowid IN (
			SELECT p.rowid FROM (` + porcjaUsunietych + `) AS dawne
			CROSS JOIN przypiecia AS p ON p.tablica = dawne.tablica AND dawne.element = `
	skasujPrzypieciaStrzalek = przypieciaDawnych + "p.strzalka LIMIT ?)"
	skasujPrzypieciaCelow    = przypieciaDawnych + "p.cel LIMIT ?)"
	skasujUsuniete           = "DELETE FROM usuniete WHERE (tablica, element) IN (" + porcjaUsunietych + ")"

	skasujKolejnosci = `
		DELETE FROM dawne_kolejnosci WHERE (tablica, lista, element) IN (
			SELECT tablica, lista, element FROM dawne_kolejnosci INDEXED BY dawne_kolejnosci_kiedy
			WHERE kiedy < ? ORDER BY kiedy LIMIT ?)`
)

// posprzataj kasuje najwyżej maksWpisow najstarszych wpisów każdego rodzaju i zwraca liczbę wszystkich skasowanych.
func posprzataj(ctx context.Context, tx *sql.Tx, teraz time.Time) (int, error) {
	slady, err := usunStareSlady(ctx, tx, teraz)
	if err != nil {
		return 0, fmt.Errorf("stare ślady: %w", err)
	}
	usuniete, err := skasujDawnoUsuniete(ctx, tx, teraz)
	if err != nil {
		return 0, fmt.Errorf("dawno usunięte elementy: %w", err)
	}
	kolejnosci, err := ileZmienionych(tx.ExecContext(ctx, skasujKolejnosci, teraz.Add(-czasSladow).Unix(), maksWpisow))
	if err != nil {
		return 0, fmt.Errorf("dawne kolejności: %w", err)
	}
	return slady + usuniete + kolejnosci, nil
}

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
// przywrócić, i ich przypięcia. Zwraca liczbę skasowanych, a resztę zostawia następnym transakcjom.
func skasujDawnoUsuniete(ctx context.Context, tx *sql.Tx, teraz time.Time) (int, error) {
	granica := teraz.Add(-czasSladow).Unix()
	przypiecia := 0
	for _, polecenie := range []string{skasujPrzypieciaStrzalek, skasujPrzypieciaCelow} {
		ile, err := ileZmienionych(tx.ExecContext(ctx, polecenie, granica, maksWpisow, maksWpisow))
		przypiecia += ile
		if err != nil || ile == maksWpisow {
			return przypiecia, err // przypięć może być więcej, a każde musi mieć cel, więc elementy jeszcze czekają
		}
	}
	if _, err := tx.ExecContext(ctx, skasujElementy, granica, maksWpisow); err != nil {
		return 0, err
	}
	usuniete, err := ileZmienionych(tx.ExecContext(ctx, skasujUsuniete, granica, maksWpisow))
	return przypiecia + usuniete, err
}
