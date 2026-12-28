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
	// maksWpisow ogranicza pracę zapisującego, bo na jego transakcję czekają wszystkie tablice. O koszcie listy decyduje
	// liczba wpisów w kawałkach, a nie liczba zmian: jeden element może ich mieć 64, a przesunięty dwa razy tyle.
	// Tyle samo starych śladów kasuje najwyżej jedna transakcja. Mniejsza porcja nie nadążałaby za śladami po listach.
	maksWpisow = 4096

	// maksPrzywroconych ogranicza pamięć na wygląd elementów przywróconych jedną listą. Tyle bajtów i tak nie zmieściłoby
	// się w kolejce wysyłania jednej karty.
	maksPrzywroconych = 1 << 20

	// maksPrzestawionych ogranicza bajty wyglądu elementów, którym jedna lista zmieniła położenie lub kolejność, tak jak
	// rozmiarPorcji kawałka. Lista ma tylko identyfikatory i miejsca, a baza czyta cały wygląd, który potem idzie do każdej karty.
	maksPrzestawionych = 512 << 10

	// MaksWspolrzedna to granica tablicy, w każdą stronę od jej środka, w dziesiątych częściach jednostki.
	MaksWspolrzedna = 1_000_000_000
)

// Bez INDEXED BY SQLite wybiera klucz główny i przegląda wszystkie wpisy tablicy.
const zostawSlady = `
		UPDATE kawalki INDEXED BY kawalki_elementu SET wersja = ?, odszedl = ?
		WHERE tablica = ? AND element = ? AND odszedl IS NULL
		RETURNING kawalek`

const ustawWersje = "UPDATE elementy SET wersja = ? WHERE tablica = ? AND id = ?"

const nieUsuniety = `
			AND NOT EXISTS (SELECT 1 FROM usuniete AS u WHERE u.tablica = elementy.tablica AND u.element = elementy.id)`

// Powody odrzucenia listy. Element z innej tablicy jest traktowany tak, jakby go nie było.
var (
	ErrBrakElementu    = errors.New("nie ma takiego elementu")
	ErrElementIstnieje = errors.New("element o tym identyfikatorze już jest")
	ErrPozaTablica     = errors.New("element wychodzi poza granicę tablicy")
	ErrZaDuzaLista     = fmt.Errorf("lista zmienia więcej niż %d wpisów elementów w kawałkach albo przestawia ponad %d KB elementów",
		maksWpisow, maksPrzestawionych>>10)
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
	Obraz     string // skrót pliku, który element pokazuje, pusty, gdy żadnego. Liczy się tylko przy zapisie.

	// Przypiecia ma tylko strzałka. Odczyt pomija przypięcia do usuniętych elementów.
	Przypiecia map[KoniecStrzalki]Przypiecie
}

// Operacja mówi, co zrobić z elementem.
type Operacja string

// Wszystkie operacje.
const (
	Dodaj           Operacja = "dodaj"
	Zmien           Operacja = "zmien"
	Przesun         Operacja = "przesun"
	NaWierzch       Operacja = "naWierzch"
	PodSpod         Operacja = "podSpod"
	CofnijKolejnosc Operacja = "cofnijKolejnosc"
	Usun            Operacja = "usun"
)

// Zmiana to jedna operacja na jednym elemencie. Tylko Dodaj i Zmien mają cały Element, a pozostałe sam Element.ID. Dodaj
// bez rodzaju przywraca element, który usunął autor listy: z dawnym wyglądem, autorem i kolejnością.
type Zmiana struct {
	Operacja Operacja
	Element  Element
	Miejsce  Punkt     // tylko przy Przesun: nowe miejsce punktu początkowego elementu
	Lista    uuid.UUID // tylko przy CofnijKolejnosc: element wraca w kolejności tam, gdzie był przed tą listą
}

// Punkt to miejsce na tablicy, w dziesiątych częściach jednostki.
type Punkt struct{ X, Y int64 }

// Lista zapisuje się w całości albo wcale. Lista o tym samym ID zapisuje się na tablicy tylko raz.
type Lista struct {
	ID, Tablica uuid.UUID
	Autor       int64 // numer konta
	Zmiany      []Zmiana
}

// Zapis to wynik zapisanej listy. Lista wysłana ponownie ma tylko Wersja, bo nic nowego się nie stało.
type Zapis struct {
	Wersja int64    // wersja tablicy po tej liście
	Skutki []Skutek // po jednym na zmianę, w tej samej kolejności. Pusty, gdy zmiana nie miała czego zmienić.
	// Dopasowane to strzałki, które serwer zmienił sam, po wszystkich zmianach listy, bo ruszył się ich cel, oraz przywrócone
	// na niej strzałki z wpisem o przypięciu. Autor listy nie zna ich stanu. Wszystkie mają ZBazy.
	Dopasowane []Skutek
	// BezWygladu znaczy, że przywrócone elementy zajmują za dużo, więc ich wygląd trzeba odczytać z kawałków.
	BezWygladu bool
}

// Skutek mówi, co po zmianie jednego elementu trzeba przekazać oglądającym.
type Skutek struct {
	Kolejnosc int64    // 0 po usunięciu
	Kawalki   []string // stare i nowe kawałki elementu, nazwane jak w Obrys.Kawalki
	ZBazy     *Element // cały element, gdy zostaje na tablicy, a lista nie ma jego wyglądu albo jest przypiętą strzałką
}

// zapisListy to to, co wspólne dla wszystkich zmian jednej listy.
type zapisListy struct {
	tx      *sql.Tx
	tablica uuid.UUID
	lista   uuid.UUID
	autor   int64
	wersja  int64
	teraz   int64    // sekundy od 1970 roku
	wpisy   int      // koszt listy: wpisy w kawałkach wstawione i zamienione w ślady, szukanie, które niczego nie znalazło, i praca nad strzałkami
	skutki  []Skutek // najpierw po jednym na zmianę, a po nich dopasowane strzałki
	ruszone []ruszony

	bajtyPrzywroconych, bajtyPrzestawionych int
}

// zapiszListe zwraca wynik zapisu i koszt listy, także przy błędzie.
// Przy błędzie wywołujący wycofuje to, co lista zdążyła zmienić.
func zapiszListe(ctx context.Context, tx *sql.Tx, l Lista, teraz time.Time) (zapis Zapis, wpisy int, err error) {
	z := zapisListy{tx: tx, tablica: l.Tablica, lista: l.ID, autor: l.Autor, teraz: teraz.Unix()}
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
		// Limit jest sprawdzany w trakcie, bo dopiero baza wie, w ilu kawałkach był element i ile zajmuje jego wygląd.
		if z.zaDuzo() {
			return Zapis{}, z.wpisy, ErrZaDuzaLista
		}
	}
	skutki := z.skutki
	dopasowane, err := z.dopasujStrzalki(ctx)
	if err != nil {
		return Zapis{}, z.wpisy, err
	}
	if err := dolaczPrzypiecia(ctx, tx, z.tablica, odczytane(z.skutki)); err != nil {
		return Zapis{}, z.wpisy, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO listy (tablica, id, wersja) VALUES (?, ?, ?)", z.tablica, l.ID, z.wersja)
	zapis = Zapis{
		Wersja: z.wersja, Skutki: skutki, Dopasowane: dopasowane,
		BezWygladu: z.bajtyPrzywroconych > maksPrzywroconych,
	}
	return zapis, z.wpisy, err
}

func (z *zapisListy) zaDuzo() bool {
	return z.wpisy > maksWpisow || z.bajtyPrzestawionych > maksPrzestawionych
}

// odczytane zwraca elementy ze skutków, które mają stan z bazy.
func odczytane(skutki []Skutek) (elementy []*Element) {
	for _, skutek := range skutki {
		if skutek.ZBazy != nil {
			elementy = append(elementy, skutek.ZBazy)
		}
	}
	return elementy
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
	case Przesun:
		return z.przesun(ctx, zmiana.Element.ID, zmiana.Miejsce)
	case NaWierzch, PodSpod:
		return z.przeniesNaSkraj(ctx, zmiana.Element.ID, zmiana.Operacja)
	case CofnijKolejnosc:
		return z.cofnijKolejnosc(ctx, zmiana.Element.ID, zmiana.Lista)
	case Usun:
		return z.usun(ctx, zmiana.Element.ID)
	default:
		return fmt.Errorf("nieznana operacja %q", zmiana.Operacja)
	}
}

func (z *zapisListy) dodaj(ctx context.Context, e Element) error {
	if err := z.sprawdzObraz(ctx, e); err != nil {
		return err
	}
	kolejnosc, err := z.noweMiejsce(ctx, nadWszystkimi)
	if err != nil {
		return err
	}
	dodany, err := z.zmieniaWiersz(ctx, `
		INSERT INTO elementy (tablica, id, rodzaj, x0, y0, x1, y1, autor, wersja, wyglad, kolejnosc)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		z.tablica, e.ID, e.Rodzaj, e.Obrys.X0, e.Obrys.Y0, e.Obrys.X1, e.Obrys.Y1, z.autor, z.wersja, string(e.Wyglad), kolejnosc)
	if err != nil {
		return err
	}
	if !dodany {
		return ErrElementIstnieje
	}
	skutek := Skutek{Kolejnosc: kolejnosc, Kawalki: e.Obrys.Kawalki()}
	if len(e.Przypiecia) > 0 { // nowego elementu bez przypięć nic jeszcze nie dotyczy
		if skutek.ZBazy, err = z.przypnij(ctx, e); err != nil {
			return err
		}
	}
	z.skutki = append(z.skutki, skutek)
	return z.wstawDoKawalkow(ctx, e)
}

func (z *zapisListy) zmien(ctx context.Context, e Element) error {
	if err := z.sprawdzObraz(ctx, e); err != nil {
		return err
	}
	var kolejnosc int64
	err := z.tx.QueryRowContext(ctx, `
		UPDATE elementy SET rodzaj = ?, x0 = ?, y0 = ?, x1 = ?, y1 = ?, wersja = ?, wyglad = ?
		WHERE tablica = ? AND id = ?`+nieUsuniety+" RETURNING kolejnosc",
		e.Rodzaj, e.Obrys.X0, e.Obrys.Y0, e.Obrys.X1, e.Obrys.Y1, z.wersja, string(e.Wyglad), z.tablica, e.ID).
		Scan(&kolejnosc)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrBrakElementu
	}
	if err != nil {
		return err
	}
	stare, err := z.zabierzZKawalkow(ctx, e.ID)
	if err != nil {
		return err
	}
	przypieta, err := z.przypnij(ctx, e)
	if err != nil {
		return err
	}
	z.skutki = append(z.skutki, Skutek{Kolejnosc: kolejnosc, Kawalki: append(stare, e.Obrys.Kawalki()...), ZBazy: przypieta})
	return z.wstawDoKawalkow(ctx, e)
}

// przesun zmienia tylko położenie: obrys przesuwa się o tyle, o ile punkt początkowy zapisany w wyglądzie.
func (z *zapisListy) przesun(ctx context.Context, id uuid.UUID, miejsce Punkt) error {
	z.ruszone = append(z.ruszone, ruszony{id: id})
	return z.przestaw(ctx, id, `
		UPDATE elementy SET
			x0 = x0 + ?1 - (wyglad ->> 'x'), x1 = x1 + ?1 - (wyglad ->> 'x'),
			y0 = y0 + ?2 - (wyglad ->> 'y'), y1 = y1 + ?2 - (wyglad ->> 'y'),
			wyglad = json_set(wyglad, '$.x', ?1, '$.y', ?2), wersja = ?3
		WHERE tablica = ?4 AND id = ?5`+nieUsuniety, miejsce.X, miejsce.Y, z.wersja, z.tablica, id)
}

// przestaw wykonuje polecenie, które zmienia położenie albo kolejność jednego elementu. Pomija element, którego nie ma, bo
// ktoś mógł go właśnie usunąć, a reszta listy ma się mimo to zapisać.
func (z *zapisListy) przestaw(ctx context.Context, id uuid.UUID, polecenie string, argumenty ...any) error {
	e, err := z.zmienZapisany(ctx, id, polecenie, argumenty...)
	if errors.Is(err, sql.ErrNoRows) {
		z.pomin()
		return nil
	}
	if err != nil {
		return err
	}
	z.bajtyPrzestawionych += len(e.Wyglad)
	stare, err := z.zabierzZKawalkow(ctx, id)
	if err != nil {
		return err
	}
	z.skutki = append(z.skutki, Skutek{Kolejnosc: e.Kolejnosc, Kawalki: append(stare, e.Obrys.Kawalki()...), ZBazy: &e})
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
	z.ruszone = append(z.ruszone, ruszony{id: id, zniknal: true})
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
	e, err := z.zmienZapisany(ctx, id, ustawWersje, z.wersja, z.tablica, id)
	if err != nil {
		return err
	}
	z.ruszone = append(z.ruszone, ruszony{id: id, wrocil: true})
	z.bajtyPrzywroconych += len(e.Wyglad)
	if z.bajtyPrzywroconych > maksPrzywroconych {
		e.Wyglad = nil
	}
	z.skutki = append(z.skutki, Skutek{Kolejnosc: e.Kolejnosc, Kawalki: e.Obrys.Kawalki(), ZBazy: &e})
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
	ile, err := ileZmienionych(z.tx.ExecContext(ctx, polecenie, argumenty...))
	return ile > 0, err
}

// zmienZapisany wykonuje polecenie dotyczące jednego elementu i zwraca go całego, już po zmianie.
func (z *zapisListy) zmienZapisany(ctx context.Context, id uuid.UUID, polecenie string, argumenty ...any) (Element, error) {
	e := Element{ID: id, Wersja: z.wersja}
	err := z.tx.QueryRowContext(ctx, polecenie+" RETURNING rodzaj, x0, y0, x1, y1, kolejnosc, autor, wyglad", argumenty...).
		Scan(&e.Rodzaj, &e.Obrys.X0, &e.Obrys.Y0, &e.Obrys.X1, &e.Obrys.Y1, &e.Kolejnosc, &e.Autor, (*[]byte)(&e.Wyglad))
	return e, err
}

// zabierzZKawalkow zostawia ślad w każdym kawałku, w którym element był, zwraca te kawałki i dolicza je do kosztu listy.
func (z *zapisListy) zabierzZKawalkow(ctx context.Context, id uuid.UUID) (stare []string, err error) {
	stare, err = zbierz(ctx, z.tx, odczytajNazweKawalka, zostawSlady, z.wersja, z.teraz, z.tablica, id)
	z.wpisy += len(stare)
	return stare, err
}

func odczytajNazweKawalka(wiersz *sql.Rows) (nazwa string, err error) {
	err = wiersz.Scan(&nazwa)
	return nazwa, err
}

// wstawDoKawalkow zamienia też ślad na zwykły wpis, gdy element wraca do kawałka. Wstawione wpisy dolicza do kosztu listy.
// Przechodzi tędy każdy element, który ma być na tablicy, więc granica jest ta sama dla wszystkich operacji.
func (z *zapisListy) wstawDoKawalkow(ctx context.Context, e Element) error {
	if !e.Obrys.naTablicy() {
		return ErrPozaTablica
	}
	kawalki, err := json.Marshal(e.Obrys.Kawalki())
	if err != nil {
		return err
	}
	// Bez WHERE SQLite wziąłby ON CONFLICT za warunek złączenia.
	ile, err := ileZmienionych(z.tx.ExecContext(ctx, `
		INSERT INTO kawalki (tablica, kawalek, element, wersja) SELECT ?, value, ?, ? FROM json_each(?) WHERE true
		ON CONFLICT DO UPDATE SET wersja = excluded.wersja, odszedl = NULL`,
		z.tablica, e.ID, z.wersja, string(kawalki)))
	z.wpisy += ile
	return err
}
