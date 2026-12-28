// Przypięcia: końce strzałek, które leżą na obrysie innego elementu i idą za nim. Po każdej liście zmian strzałki dopasowuje
// się do celów w tej samej transakcji.

package magazyn

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"uuid"
)

const (
	rodzajStrzalki = "strzalka"
	rodzajCelu     = "ksztalt" // jedyny rodzaj, do którego obrysu można przypiąć koniec
)

// kosztSprawdzenia dolicza się do kosztu listy za każdą strzałkę, także nieruszoną i usuniętą, bo odczyt jej i jej celów zajmuje
// zapisującego dłużej niż jeden wpis w kawałku. Z tą wartością przesunięcie kształtu z największą liczbą strzałek trwa podobnie
// długo co wiadomość pełna przesunięć.
const kosztSprawdzenia = 4

// KoniecStrzalki to nazwa jednego z dwóch końców.
type KoniecStrzalki string

// Oba końce strzałki.
const (
	Poczatek KoniecStrzalki = "poczatek"
	Koniec   KoniecStrzalki = "koniec"
)

// Przypiecie to miejsce na obrysie celu: część jego szerokości i wysokości, od 0 do 1.
type Przypiecie struct {
	Cel  uuid.UUID
	X, Y float64
}

// ErrZlyCel odrzuca listę, która przypina strzałkę do czegoś, co nie jest kształtem z tej tablicy.
var ErrZlyCel = errors.New("strzałkę można przypiąć tylko do kształtu, który jest na tej tablicy")

// ruszony to element, którego zmiana mogła rozsunąć strzałkę i jej cel.
type ruszony struct {
	id      uuid.UUID
	zniknal bool
	wrocil  bool
}

const (
	strzalkiElementu = `
		SELECT strzalka FROM przypiecia WHERE tablica = ?1 AND strzalka = ?2
		UNION ALL SELECT strzalka FROM przypiecia WHERE tablica = ?1 AND cel = ?2 LIMIT ?3`

	celeStrzalki = `
		SELECT p.koniec, p.cel, p.x, p.y, coalesce(e.rodzaj, ''),
			coalesce(e.wyglad ->> 'x', 0), coalesce(e.wyglad ->> 'y', 0),
			coalesce(e.wyglad ->> 'szerokosc', 0), coalesce(e.wyglad ->> 'wysokosc', 0),
			EXISTS (SELECT 1 FROM usuniete AS u WHERE u.tablica = p.tablica AND u.element = p.cel)
		FROM przypiecia AS p LEFT JOIN elementy AS e ON e.tablica = p.tablica AND e.id = p.cel
		WHERE p.tablica = ? AND p.strzalka = ?`

	// CROSS JOIN ustala kolejność: najpierw podane strzałki, a potem ich wpisy po kluczu.
	przypieciaStrzalek = `
		SELECT p.strzalka, p.koniec, p.cel, p.x, p.y
		FROM json_each(?2) AS s CROSS JOIN przypiecia AS p ON p.tablica = ?1 AND p.strzalka = s.value
		WHERE NOT EXISTS (SELECT 1 FROM usuniete AS u WHERE u.tablica = p.tablica AND u.element = p.cel)`
)

// przypnij zapisuje przypięcia elementu z listy i zwraca go, jeśli jakieś ma: które z nich są widoczne, wie dopiero baza.
func (z *zapisListy) przypnij(ctx context.Context, e Element) (przypieta *Element, err error) {
	z.ruszone = append(z.ruszone, ruszony{id: e.ID})
	if err := z.zapiszPrzypiecia(ctx, e); err != nil || len(e.Przypiecia) == 0 {
		return nil, err
	}
	e.Przypiecia = nil // uzupełni je dolaczPrzypiecia
	return &e, nil
}

// zapiszPrzypiecia zastępuje przypięcia elementu podanymi. Czy cele istnieją, sprawdza dopiero dopasujStrzalki, bo lista
// może dodać cel po strzałce.
func (z *zapisListy) zapiszPrzypiecia(ctx context.Context, e Element) error {
	for _, koniec := range []KoniecStrzalki{Poczatek, Koniec} {
		p, przypiety := e.Przypiecia[koniec]
		if !przypiety {
			// Wpisu do usuniętego celu przeglądarka nie zna, więc jego brak w elemencie nie znaczy, że ktoś odpiął koniec.
			_, err := z.tx.ExecContext(ctx, `
				DELETE FROM przypiecia WHERE tablica = ? AND strzalka = ? AND koniec = ? AND NOT EXISTS (
					SELECT 1 FROM usuniete AS u WHERE u.tablica = przypiecia.tablica AND u.element = przypiecia.cel)`,
				z.tablica, e.ID, koniec)
			if err != nil {
				return err
			}
			continue
		}
		_, err := z.tx.ExecContext(ctx, `
			INSERT INTO przypiecia (tablica, strzalka, koniec, cel, x, y) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET cel = excluded.cel, x = excluded.x, y = excluded.y`,
			z.tablica, e.ID, koniec, p.Cel, p.X, p.Y)
		if err != nil {
			return err
		}
	}
	return nil
}

// dopasujStrzalki po wszystkich zmianach listy przesuwa przypięte końce na obrysy celów. Dzięki temu nie ma znaczenia,
// czy lista najpierw rusza cel, czy strzałkę. Do kosztu listy liczy się każde znalezione przypięcie i każda sprawdzona strzałka.
// Zwraca skutki tylko dla zmienionych i przywróconych strzałek.
func (z *zapisListy) dopasujStrzalki(ctx context.Context) ([]Skutek, error) {
	skutkiZmian := len(z.skutki)
	// Strzałki i to, czy trzeba je pokazać na nowo także wtedy, gdy się nie ruszą, bo ich cel zniknął albo wrócił.
	odswiez := map[uuid.UUID]bool{}
	var strzalki []uuid.UUID
	wrocily := map[uuid.UUID]bool{}
	for _, r := range z.ruszone {
		wrocily[r.id] = wrocily[r.id] || r.wrocil
		znalezione, err := zbierz(ctx, z.tx, odczytajID, strzalkiElementu, z.tablica, r.id, maksWpisow+1)
		if err != nil {
			return nil, err
		}
		for _, id := range znalezione {
			if _, znana := odswiez[id]; !znana {
				strzalki = append(strzalki, id)
			}
			odswiez[id] = odswiez[id] || (id != r.id && (r.zniknal || r.wrocil))
		}
		if z.wpisy += len(znalezione); z.zaDuzo() {
			return nil, ErrZaDuzaLista
		}
	}
	for _, id := range strzalki {
		if z.wpisy += kosztSprawdzenia; z.zaDuzo() {
			return nil, ErrZaDuzaLista
		}
		if err := z.dopasuj(ctx, id, odswiez[id], wrocily); err != nil {
			return nil, err
		}
		if z.zaDuzo() {
			return nil, ErrZaDuzaLista
		}
	}
	return append([]Skutek(nil), z.skutki[skutkiZmian:]...), nil
}

func odczytajID(wiersz *sql.Rows) (id uuid.UUID, err error) {
	err = wiersz.Scan(&id)
	return id, err
}

// dopasuj zapisuje strzałkę od nowa, gdy jej końce nie leżą na celach albo gdy trzeba ją odświeżyć. Przywróconą na tej samej
// liście, która leży na miejscu, tylko oddaje.
func (z *zapisListy) dopasuj(ctx context.Context, id uuid.UUID, odswiez bool, wrocily map[uuid.UUID]bool) error {
	var od, do Punkt
	var o Obrys
	err := z.tx.QueryRowContext(ctx, `
		SELECT wyglad ->> 'x', wyglad ->> 'y', (wyglad ->> 'x') + (wyglad ->> 'dx'), (wyglad ->> 'y') + (wyglad ->> 'dy'),
			x0, y0, x1, y1
		FROM elementy WHERE tablica = ? AND id = ? AND rodzaj = ?`+nieUsuniety, z.tablica, id, rodzajStrzalki).
		Scan(&od.X, &od.Y, &do.X, &do.Y, &o.X0, &o.Y0, &o.X1, &o.Y1)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // usunięta strzałka dopasuje się po przywróceniu
	}
	if err != nil {
		return err
	}
	noweOd, noweDo, err := z.konceNaCelach(ctx, id, od, do, wrocily)
	if err != nil {
		return err
	}
	if noweOd == od && noweDo == do {
		if wrocily[id] {
			return z.oddajPrzywrocona(ctx, id)
		}
		if !odswiez {
			return nil
		}
	}
	// Obrys wystaje poza końce tak samo przy każdej długości i kierunku.
	zapas := min(od.X, do.X) - o.X0
	return z.przestaw(ctx, id, `
		UPDATE elementy SET x0 = ?, y0 = ?, x1 = ?, y1 = ?, wersja = ?,
			wyglad = json_set(wyglad, '$.x', ?, '$.y', ?, '$.dx', ?, '$.dy', ?)
		WHERE tablica = ? AND id = ?`,
		min(noweOd.X, noweDo.X)-zapas, min(noweOd.Y, noweDo.Y)-zapas, max(noweOd.X, noweDo.X)+zapas, max(noweOd.Y, noweDo.Y)+zapas,
		z.wersja, noweOd.X, noweOd.Y, noweDo.X-noweOd.X, noweDo.Y-noweOd.Y, z.tablica, id)
}

// oddajPrzywrocona dopisuje do skutków strzałkę, która wróciła i leży na miejscu. Autor listy musi ją dostać, bo gdy jej nie
// było, jej cel mógł zniknąć albo wrócić, a po zmianie strzałki bez znanego mu przypięcia odpiąłby ją wszystkim. Kawałki
// zapisało już przywroc: drugi zapis podwoiłby koszt i cofnięcie dużego usunięcia przekroczyłoby limit.
func (z *zapisListy) oddajPrzywrocona(ctx context.Context, id uuid.UUID) error {
	e, err := z.zmienZapisany(ctx, id, ustawWersje, z.wersja, z.tablica, id)
	if err != nil {
		return err
	}
	z.skutki = append(z.skutki, Skutek{Kolejnosc: e.Kolejnosc, Kawalki: e.Obrys.Kawalki(), ZBazy: &e})
	return nil
}

// celKonca to przypięcie jednego końca razem z położeniem celu.
type celKonca struct {
	koniec              KoniecStrzalki
	przypiecie          Przypiecie
	rodzaj              string // pusty, gdy celu nie ma na tej tablicy
	rog                 Punkt
	szerokosc, wysokosc int64
	usuniety            bool
}

// miejsce zaokrągla tak samo jak przeglądarka, więc koniec strzałki trafia u wszystkich w to samo miejsce.
func (c celKonca) miejsce() Punkt {
	return Punkt{
		X: c.rog.X + int64(math.Round(c.przypiecie.X*float64(c.szerokosc))),
		Y: c.rog.Y + int64(math.Round(c.przypiecie.Y*float64(c.wysokosc))),
	}
}

// konceNaCelach zwraca, gdzie powinny być końce strzałki. Koniec wolny albo przypięty do usuniętego celu zostaje w miejscu.
func (z *zapisListy) konceNaCelach(ctx context.Context, strzalka uuid.UUID, od, do Punkt, wrocily map[uuid.UUID]bool) (Punkt, Punkt, error) {
	cele, err := zbierz(ctx, z.tx, odczytajCelKonca, celeStrzalki, z.tablica, strzalka)
	if err != nil {
		return od, do, err
	}
	konce := map[KoniecStrzalki]*Punkt{Poczatek: &od, Koniec: &do}
	for _, c := range cele {
		koniec := konce[c.koniec]
		switch {
		case c.rodzaj != rodzajCelu:
			return od, do, ErrZlyCel
		case c.usuniety:
		case wrocily[c.przypiecie.Cel] && *koniec != c.miejsce():
			// Gdy celu nie było, ktoś przesunął ten koniec, więc powrót celu już go nie przypina.
			_, err := z.tx.ExecContext(ctx, "DELETE FROM przypiecia WHERE tablica = ? AND strzalka = ? AND koniec = ?",
				z.tablica, strzalka, c.koniec)
			if err != nil {
				return od, do, err
			}
		default:
			*koniec = c.miejsce()
		}
	}
	return od, do, nil
}

func odczytajCelKonca(wiersz *sql.Rows) (c celKonca, err error) {
	err = wiersz.Scan(&c.koniec, &c.przypiecie.Cel, &c.przypiecie.X, &c.przypiecie.Y, &c.rodzaj,
		&c.rog.X, &c.rog.Y, &c.szerokosc, &c.wysokosc, &c.usuniety)
	return c, err
}

// dolaczPrzypiecia uzupełnia strzałki odczytane z bazy. Przypięcia do usuniętych elementów pomija.
func dolaczPrzypiecia(ctx context.Context, baza pytajacy, tablica uuid.UUID, elementy []*Element) error {
	strzalki := map[uuid.UUID][]*Element{} // jedna lista mogła ruszyć tę samą strzałkę kilka razy
	var identyfikatory []uuid.UUID
	for _, e := range elementy {
		if e.Rodzaj != rodzajStrzalki {
			continue
		}
		if strzalki[e.ID] == nil {
			identyfikatory = append(identyfikatory, e.ID)
		}
		strzalki[e.ID] = append(strzalki[e.ID], e)
	}
	if len(identyfikatory) == 0 {
		return nil
	}
	szukane, err := json.Marshal(identyfikatory)
	if err != nil {
		return err
	}
	err = poWierszach(ctx, baza, func(wiersz *sql.Rows) (bool, error) {
		var strzalka uuid.UUID
		var koniec KoniecStrzalki
		var p Przypiecie
		if err := wiersz.Scan(&strzalka, &koniec, &p.Cel, &p.X, &p.Y); err != nil {
			return false, err
		}
		for _, e := range strzalki[strzalka] {
			if e.Przypiecia == nil {
				e.Przypiecia = map[KoniecStrzalki]Przypiecie{}
			}
			e.Przypiecia[koniec] = p
		}
		return true, nil
	}, przypieciaStrzalek, tablica, string(szukane))
	if err != nil {
		return fmt.Errorf("przypięcia strzałek: %w", err)
	}
	return nil
}
