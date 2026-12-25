// Elementy tablicy i zapis jednej listy zmian w trwającej transakcji.

package magazyn

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"
)

const (
	// czasSladow to czas, przez który pamiętamy ślady odejść i usunięte elementy.
	czasSladow = 7 * 24 * time.Hour

	// maksWpisow ogranicza pracę zapisującego, bo na jego transakcję czekają wszystkie tablice. O koszcie listy decyduje
	// liczba wpisów w kawałkach, a nie liczba zmian: jeden element może ich mieć 64, a przesunięty dwa razy tyle.
	// Tyle samo starych śladów kasuje najwyżej jedna transakcja. Mniejsza porcja nie nadążałaby za śladami po listach.
	maksWpisow = 4096

	// maksPrzywroconych ogranicza pamięć na wygląd elementów przywróconych jedną listą. Tyle bajtów i tak nie zmieściłoby
	// się w kolejce wysyłania jednej karty.
	maksPrzywroconych = 1 << 20
)

// Bez INDEXED BY SQLite wybiera klucz główny i przegląda wszystkie wpisy tablicy albo całej bazy.
const (
	zostawSlady = `
		UPDATE kawalki INDEXED BY kawalki_elementu SET wersja = ?, odszedl = ?
		WHERE tablica = ? AND element = ? AND odszedl IS NULL
		RETURNING kawalek`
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

// Powody odrzucenia listy. Element z innej tablicy jest traktowany tak, jakby go nie było.
var (
	ErrBrakElementu    = errors.New("nie ma takiego elementu")
	ErrElementIstnieje = errors.New("element o tym identyfikatorze już jest")
	ErrZaDuzaLista     = fmt.Errorf("lista zmienia więcej niż %d wpisów elementów w kawałkach", maksWpisow)
)

// Element to jedna rzecz na tablicy. Autora, kolejność i wersję ustala magazyn.
type Element struct {
	ID        uuid.UUID
	Rodzaj    string
	Obrys     Obrys
	Kolejnosc int64 // element z większą leży wyżej
	Autor     int64 // numer konta
	Wersja    int64 // wersja tablicy po ostatniej zmianie elementu
	Wyglad    json.RawMessage
}

// Operacja mówi, co zrobić z elementem.
type Operacja string

// Wszystkie operacje.
const (
	Dodaj Operacja = "dodaj"
	Zmien Operacja = "zmien"
	Usun  Operacja = "usun"
)

// Zmiana to jedna operacja na jednym elemencie. Przy Usun liczy się tylko Element.ID. Dodaj bez rodzaju przywraca
// element, który usunął autor listy: z dawnym wyglądem, autorem i kolejnością.
type Zmiana struct {
	Operacja Operacja
	Element  Element
}

// Lista zapisuje się w całości albo wcale. Lista o tym samym ID zapisuje się na tablicy tylko raz.
type Lista struct {
	ID, Tablica uuid.UUID
	Autor       int64 // numer konta
	Zmiany      []Zmiana
}

// Zapis to wynik zapisanej listy. Lista wysłana ponownie ma tylko Wersja, bo nic nowego się nie stało.
type Zapis struct {
	Wersja int64    // wersja tablicy po tej liście
	Skutki []Skutek // po jednym na zmianę, w tej samej kolejności. Pusty, gdy nie było czego usunąć albo przywrócić.
	// BezWygladu znaczy, że przywrócone elementy zajmują za dużo, więc ich wygląd trzeba odczytać z kawałków.
	BezWygladu bool
}

// Skutek mówi, co po zmianie jednego elementu trzeba przekazać oglądającym.
type Skutek struct {
	Kolejnosc   int64    // 0 po usunięciu
	Kawalki     []string // stare i nowe kawałki elementu, nazwane jak w Obrys.Kawalki
	Przywrocony *Element // tylko po przywróceniu
}

// zapisListy to to, co wspólne dla wszystkich zmian jednej listy.
type zapisListy struct {
	tx      *sql.Tx
	tablica uuid.UUID
	autor   int64
	wersja  int64
	teraz   int64 // sekundy od 1970 roku
	wpisy   int   // koszt listy: wpisy w kawałkach wstawione i zamienione w ślady oraz szukanie, które niczego nie znalazło
	skutki  []Skutek

	bajtyPrzywroconych int
}

// zapiszListe zwraca wynik zapisu i koszt listy, także przy błędzie.
// Przy błędzie wywołujący wycofuje to, co lista zdążyła zmienić.
func zapiszListe(ctx context.Context, tx *sql.Tx, l Lista, teraz time.Time) (zapis Zapis, wpisy int, err error) {
	z := zapisListy{tx: tx, tablica: l.Tablica, autor: l.Autor, teraz: teraz.Unix()}
	err = tx.QueryRowContext(ctx, "SELECT wersja FROM listy WHERE tablica = ? AND id = ?", z.tablica, l.ID).
		Scan(&z.wersja)
	if !errors.Is(err, sql.ErrNoRows) {
		return Zapis{Wersja: z.wersja}, 0, err // lista jest już zapisana albo baza zwróciła błąd
	}
	err = tx.QueryRowContext(ctx, "UPDATE tablice SET wersja = wersja + 1 WHERE id = ? RETURNING wersja", z.tablica).
		Scan(&z.wersja)
	if err != nil {
		return Zapis{}, 0, fmt.Errorf("tablica %s: %w", z.tablica, err)
	}
	for i, zmiana := range l.Zmiany {
		if err := z.wykonaj(ctx, zmiana); err != nil {
			return Zapis{}, z.wpisy, fmt.Errorf("zmiana %d: %w", i+1, err)
		}
		// Limit jest sprawdzany w trakcie, bo dopiero baza wie, w ilu kawałkach był element zmieniany lub usuwany.
		if z.wpisy > maksWpisow {
			return Zapis{}, z.wpisy, ErrZaDuzaLista
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO listy (tablica, id, wersja) VALUES (?, ?, ?)", z.tablica, l.ID, z.wersja)
	zapis = Zapis{Wersja: z.wersja, Skutki: z.skutki, BezWygladu: z.bajtyPrzywroconych > maksPrzywroconych}
	return zapis, z.wpisy, err
}

func (z *zapisListy) wykonaj(ctx context.Context, zmiana Zmiana) error {
	switch zmiana.Operacja {
	case Dodaj:
		if zmiana.Element.Rodzaj == "" {
			return z.przywroc(ctx, zmiana.Element.ID)
		}
		return z.dodaj(ctx, zmiana.Element)
	case Zmien:
		return z.zmien(ctx, zmiana.Element)
	case Usun:
		return z.usun(ctx, zmiana.Element.ID)
	default:
		return fmt.Errorf("nieznana operacja %q", zmiana.Operacja)
	}
}

func (z *zapisListy) dodaj(ctx context.Context, e Element) error {
	kolejnosc, err := z.zmienWiersz(ctx, ErrElementIstnieje, `
		INSERT INTO elementy (tablica, id, rodzaj, x0, y0, x1, y1, autor, wersja, wyglad, kolejnosc)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10,
			(SELECT coalesce(max(kolejnosc), 0) + 1 FROM elementy WHERE tablica = ?1))
		ON CONFLICT DO NOTHING`,
		z.tablica, e.ID, e.Rodzaj, e.Obrys.X0, e.Obrys.Y0, e.Obrys.X1, e.Obrys.Y1, z.autor, z.wersja, string(e.Wyglad))
	if err != nil {
		return err
	}
	z.skutki = append(z.skutki, Skutek{Kolejnosc: kolejnosc, Kawalki: e.Obrys.Kawalki()})
	return z.wstawDoKawalkow(ctx, e)
}

func (z *zapisListy) zmien(ctx context.Context, e Element) error {
	kolejnosc, err := z.zmienWiersz(ctx, ErrBrakElementu, `
		UPDATE elementy SET rodzaj = ?, x0 = ?, y0 = ?, x1 = ?, y1 = ?, wersja = ?, wyglad = ?
		WHERE tablica = ? AND id = ?
			AND NOT EXISTS (SELECT 1 FROM usuniete AS u WHERE u.tablica = elementy.tablica AND u.element = elementy.id)`,
		e.Rodzaj, e.Obrys.X0, e.Obrys.Y0, e.Obrys.X1, e.Obrys.Y1, z.wersja, string(e.Wyglad), z.tablica, e.ID)
	if err != nil {
		return err
	}
	stare, err := z.zabierzZKawalkow(ctx, e.ID)
	if err != nil {
		return err
	}
	z.skutki = append(z.skutki, Skutek{Kolejnosc: kolejnosc, Kawalki: append(stare, e.Obrys.Kawalki()...)})
	return z.wstawDoKawalkow(ctx, e)
}

// usun zostawia element w bazie, żeby dało się go przywrócić. Pomija taki, którego nie ma, bo ktoś mógł go właśnie usunąć.
func (z *zapisListy) usun(ctx context.Context, id uuid.UUID) error {
	jest, err := z.zmieniaWiersz(ctx, `
		INSERT INTO usuniete (tablica, element, kto, kiedy) SELECT tablica, id, ?, ? FROM elementy WHERE tablica = ? AND id = ?
		ON CONFLICT DO NOTHING`, z.autor, z.teraz, z.tablica, id)
	if err != nil {
		return err
	}
	if !jest {
		z.pomin()
		return nil
	}
	stare, err := z.zabierzZKawalkow(ctx, id)
	z.skutki = append(z.skutki, Skutek{Kawalki: stare})
	return err
}

// przywroc pomija element, którego autor listy nie usunął albo którego nie ma już w bazie.
func (z *zapisListy) przywroc(ctx context.Context, id uuid.UUID) error {
	usuniety, err := z.zmieniaWiersz(ctx, "DELETE FROM usuniete WHERE tablica = ? AND element = ? AND kto = ?",
		z.tablica, id, z.autor)
	if err != nil {
		return err
	}
	if !usuniety {
		z.pomin()
		return nil
	}
	e := Element{ID: id, Wersja: z.wersja}
	err = z.tx.QueryRowContext(ctx, `
		UPDATE elementy SET wersja = ? WHERE tablica = ? AND id = ?
		RETURNING rodzaj, x0, y0, x1, y1, kolejnosc, autor, wyglad`, z.wersja, z.tablica, id).
		Scan(&e.Rodzaj, &e.Obrys.X0, &e.Obrys.Y0, &e.Obrys.X1, &e.Obrys.Y1, &e.Kolejnosc, &e.Autor, (*[]byte)(&e.Wyglad))
	if err != nil {
		return err
	}
	z.bajtyPrzywroconych += len(e.Wyglad)
	if z.bajtyPrzywroconych > maksPrzywroconych {
		e.Wyglad = nil
	}
	z.skutki = append(z.skutki, Skutek{Kolejnosc: e.Kolejnosc, Kawalki: e.Obrys.Kawalki(), Przywrocony: &e})
	return z.wstawDoKawalkow(ctx, e)
}

// pomin zostawia pusty skutek, żeby następne pasowały numerem do swoich zmian. Samo szukanie liczy się jak jeden wpis,
// bo inaczej transakcja z takich list nie miałaby końca.
func (z *zapisListy) pomin() {
	z.skutki = append(z.skutki, Skutek{})
	z.wpisy++
}

// zmieniaWiersz wykonuje polecenie dotyczące jednego wiersza i mówi, czy go znalazło.
func (z *zapisListy) zmieniaWiersz(ctx context.Context, polecenie string, argumenty ...any) (bool, error) {
	wynik, err := z.tx.ExecContext(ctx, polecenie, argumenty...)
	if err != nil {
		return false, err
	}
	ile, err := wynik.RowsAffected()
	return ile > 0, err
}

// zmienWiersz wykonuje polecenie dotyczące jednego elementu i zwraca jego kolejność albo podany błąd, gdy polecenie
// nie zmieniło niczego.
func (z *zapisListy) zmienWiersz(ctx context.Context, gdyNic error, polecenie string, argumenty ...any) (kolejnosc int64, err error) {
	err = z.tx.QueryRowContext(ctx, polecenie+" RETURNING kolejnosc", argumenty...).Scan(&kolejnosc)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, gdyNic
	}
	return kolejnosc, err
}

// zabierzZKawalkow zostawia ślad w każdym kawałku, w którym element był, zwraca te kawałki i dolicza je do kosztu listy.
func (z *zapisListy) zabierzZKawalkow(ctx context.Context, id uuid.UUID) (stare []string, err error) {
	wiersze, err := z.tx.QueryContext(ctx, zostawSlady, z.wersja, z.teraz, z.tablica, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = wiersze.Close() }() // błąd odczytu zwraca Err
	for wiersze.Next() {
		var kawalek string
		if err := wiersze.Scan(&kawalek); err != nil {
			return nil, err
		}
		stare = append(stare, kawalek)
	}
	z.wpisy += len(stare)
	return stare, wiersze.Err()
}

// wstawDoKawalkow zamienia też ślad na zwykły wpis, gdy element wraca do kawałka. Wstawione wpisy dolicza do kosztu listy.
func (z *zapisListy) wstawDoKawalkow(ctx context.Context, e Element) error {
	kawalki, err := json.Marshal(e.Obrys.Kawalki())
	if err != nil {
		return err
	}
	// Bez WHERE SQLite wziąłby ON CONFLICT za warunek złączenia.
	wynik, err := z.tx.ExecContext(ctx, `
		INSERT INTO kawalki (tablica, kawalek, element, wersja) SELECT ?, value, ?, ? FROM json_each(?) WHERE true
		ON CONFLICT DO UPDATE SET wersja = excluded.wersja, odszedl = NULL`,
		z.tablica, e.ID, z.wersja, string(kawalki))
	if err != nil {
		return err
	}
	ile, err := wynik.RowsAffected()
	z.wpisy += int(ile)
	return err
}

// usunStareSlady kasuje najwyżej maksWpisow najstarszych śladów starszych niż czasSladow i zapamiętuje, od której wersji
// różnice są nadal pełne. Zwraca liczbę skasowanych, a resztę zostawia następnym transakcjom.
func usunStareSlady(ctx context.Context, tx *sql.Tx, teraz time.Time) (int, error) {
	granica := teraz.Add(-czasSladow).Unix()
	if _, err := tx.ExecContext(ctx, przesunPoczatekSladow, granica, maksWpisow); err != nil {
		return 0, err
	}
	wynik, err := tx.ExecContext(ctx, skasujSlady, granica, maksWpisow)
	if err != nil {
		return 0, err
	}
	ile, err := wynik.RowsAffected()
	return int(ile), err
}

// skasujDawnoUsuniete kasuje na stałe najwyżej maksWpisow najdawniej usuniętych elementów, których nie da się już
// przywrócić. Zwraca ich liczbę, a resztę zostawia następnym transakcjom.
func skasujDawnoUsuniete(ctx context.Context, tx *sql.Tx, teraz time.Time) (int, error) {
	granica := teraz.Add(-czasSladow).Unix()
	if _, err := tx.ExecContext(ctx, skasujElementy, granica, maksWpisow); err != nil {
		return 0, err
	}
	wynik, err := tx.ExecContext(ctx, skasujUsuniete, granica, maksWpisow)
	if err != nil {
		return 0, err
	}
	ile, err := wynik.RowsAffected()
	return int(ile), err
}
