// Odczyt kawałka porcjami: cały albo tylko to, co zmieniło się od podanej wersji tablicy.

package magazyn

import (
	"context"
	"database/sql"
	"fmt"
	"uuid"
)

const (
	// rozmiarPorcji ogranicza pamięć, bo porcja czeka w niej, aż przeglądarka ją odbierze. Zwykły kawałek mieści się w jednej.
	rozmiarPorcji = 512 << 10 // bajtów

	// Przybliżony rozmiar tego, co przeglądarka dostanie poza wyglądem: pól elementu, przypięć i identyfikatora ze śladu.
	rozmiarPol      = 128
	rozmiarSladu    = 40
	rozmiarPrzypiec = 200 // obu końców strzałki, choćby były wolne
)

// wpisyPoKolei zwraca elementy i ślady nowsze niż wersja ?4, z kawałka ?2 i te, które ładują się zawsze (?3).
// Zaczyna za elementem ?5. Przy wersji 0 pomija ślady, bo czytający nie ma czego usuwać.
const (
	elementyKawalka = `
		SELECT k.element, false AS slad, e.rodzaj, e.x0, e.y0, e.x1, e.y1, e.kolejnosc, e.autor, e.wersja, e.wyglad
		FROM kawalki k JOIN elementy e ON e.tablica = k.tablica AND e.id = k.element
		WHERE k.tablica = ?1 AND k.wersja > ?4 AND k.element > ?5 AND k.odszedl IS NULL AND k.kawalek = `
	sladyKawalka = `
		SELECT element, true, '', 0, 0, 0, 0, 0, 0, 0, ''
		FROM kawalki
		WHERE ?4 > 0 AND tablica = ?1 AND wersja > ?4 AND element > ?5 AND odszedl IS NOT NULL AND kawalek = `
	wpisyPoKolei = elementyKawalka + "?2 UNION ALL " + elementyKawalka + "?3 UNION ALL " +
		sladyKawalka + "?2 UNION ALL " + sladyKawalka + "?3 ORDER BY 1"
)

// Postep mówi, co czytający już ma. Resztę pól ustala CzytajKawalek, gdy kawałek nie mieści się w jednej porcji.
type Postep struct {
	Od int64 // wersja tablicy, do której czytający zna kawałek. Zero oznacza prośbę o cały.

	do     int64 // wersja z chwili pierwszej porcji
	odNowa bool
	po     string // ostatni przeczytany element, pusty przed pierwszą porcją
}

// Odczyt to porcja całego kawałka albo różnic. Pierwsza porcja z OdNowa zastępuje to, co czytający miał.
// Potem przy każdej czytający najpierw usuwa Usuniete, a potem wstawia Elementy. Ten sam element może być w obu, gdy
// zaczął albo przestał ładować się zawsze.
type Odczyt struct {
	Wersja   int64 // wersja tablicy, od której prosić o następne różnice, gdy przyjdą wszystkie porcje
	OdNowa   bool
	Elementy []Element
	Usuniete []uuid.UUID
	Dalej    bool   // to nie jest ostatnia porcja
	Postep   Postep // z czym prosić o następną
}

// CzytajKawalek zwraca następną porcję tego, czego czytający jeszcze nie ma. Element, który ładuje się zawsze, jest
// w odczycie każdego kawałka. Porcje pochodzą z różnych chwil, więc o zmianach zapisanych po pierwszej z nich czytający
// musi dowiadywać się osobno.
func (m *Magazyn) CzytajKawalek(ctx context.Context, tablica uuid.UUID, k Kawalek, p Postep) (Odczyt, error) {
	// Transakcja sprawia, że wersja i elementy pochodzą z tej samej chwili.
	tx, err := m.odczyt.BeginTx(ctx, nil)
	if err != nil {
		return Odczyt{}, err
	}
	defer func() { _ = tx.Rollback() }() // odczyt nie ma czego zatwierdzać

	var wersja, sladyOd int64
	err = tx.QueryRowContext(ctx, "SELECT wersja, slady_od FROM tablice WHERE id = ?", tablica).Scan(&wersja, &sladyOd)
	if err != nil {
		return Odczyt{}, fmt.Errorf("tablica %s: %w", tablica, err)
	}
	// Ślady mogą zniknąć także między porcjami różnic.
	brakSladow := !p.odNowa && p.Od < sladyOd
	if p.po == "" || brakSladow {
		// Wersja z przyszłości zdarza się po przywróceniu bazy ze starszej kopii.
		p = Postep{Od: p.Od, do: wersja, odNowa: p.Od == 0 || brakSladow || p.Od > wersja}
	}
	return czytajPorcje(ctx, tx, tablica, k, p)
}

func czytajPorcje(ctx context.Context, tx *sql.Tx, tablica uuid.UUID, k Kawalek, p Postep) (Odczyt, error) {
	od := p.Od
	if p.odNowa {
		od = 0
	}
	o := Odczyt{Wersja: p.do, OdNowa: p.odNowa && p.po == ""}
	bajty := 0
	dopisz := func(wiersz *sql.Rows) (bool, error) {
		var e Element
		var slad bool
		err := wiersz.Scan(&e.ID, &slad, &e.Rodzaj, &e.Obrys.X0, &e.Obrys.Y0, &e.Obrys.X1, &e.Obrys.Y1,
			&e.Kolejnosc, &e.Autor, &e.Wersja, (*[]byte)(&e.Wyglad))
		if err != nil {
			return false, err
		}
		// Element i jego ślad muszą trafić do tej samej porcji, bo następna zaczyna się za nim.
		if id := e.ID.String(); id != p.po {
			if bajty >= rozmiarPorcji {
				o.Dalej, o.Postep = true, p
				return false, nil
			}
			p.po = id
		}
		if slad {
			o.Usuniete = append(o.Usuniete, e.ID)
			bajty += rozmiarSladu
		} else {
			o.Elementy = append(o.Elementy, e)
			bajty += rozmiarPol + len(e.Wyglad)
			if e.Rodzaj == rodzajStrzalki {
				bajty += rozmiarPrzypiec
			}
		}
		return true, nil
	}
	err := poWierszach(ctx, tx, dopisz, wpisyPoKolei, tablica, k.String(), WszystkieKawalki, od, p.po)
	if err != nil {
		return Odczyt{}, err
	}
	elementy := make([]*Element, len(o.Elementy))
	for i := range o.Elementy {
		elementy[i] = &o.Elementy[i]
	}
	return o, dolaczPrzypiecia(ctx, tx, tablica, elementy)
}
