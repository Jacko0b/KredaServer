// Testy przywracania usuniętych elementów: kto może przywrócić, co wraca i kiedy element znika na stałe.

package magazyn

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"uuid"
)

func listaOsoby(tablica uuid.UUID, autor int64, zmiany ...Zmiana) Lista {
	return Lista{ID: uuid.NewV4(), Tablica: tablica, Autor: autor, Zmiany: zmiany}
}

func operacje(o Operacja, elementy ...Element) (zmiany []Zmiana) {
	for _, e := range elementy {
		zmiany = append(zmiany, Zmiana{Operacja: o, Element: Element{ID: e.ID}})
	}
	return zmiany
}

func zawartosc(t *testing.T, m *Magazyn, tablica uuid.UUID) map[uuid.UUID]Element {
	t.Helper()
	o, err := m.CzytajKawalek(t.Context(), tablica, Kawalek{}, Postep{})
	if err != nil {
		t.Fatal(err)
	}
	elementy := map[uuid.UUID]Element{}
	for _, e := range o.Elementy {
		elementy[e.ID] = e
	}
	return elementy
}

func TestPrzywroconyElementMaDawnyWygladAutoraIKolejnosc(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	const ola, kuba = 1, 2
	dol, gora := duzyElement(uuid.NewV4(), 0), duzyElement(uuid.NewV4(), 0)
	dol.Wyglad = json.RawMessage(`{"kolor":"#ff0000"}`)
	zapiszListy(t, m,
		listaOsoby(id, kuba, Zmiana{Operacja: Dodaj, Element: dol}),
		listaOsoby(id, ola, Zmiana{Operacja: Dodaj, Element: gora}))
	przed := zawartosc(t, m, id)

	zapiszListy(t, m, listaOsoby(id, ola, operacje(Usun, dol, gora)...))
	if jest := zawartosc(t, m, id); len(jest) != 0 {
		t.Fatalf("po usunięciu zostało %+v", jest)
	}
	zapis, err := m.Zapisz(t.Context(), listaOsoby(id, ola, operacje(Dodaj, dol, gora)...))
	if err != nil {
		t.Fatal(err)
	}

	po := zawartosc(t, m, id)
	for i, e := range []Element{dol, gora} {
		chce := przed[e.ID]
		chce.Wersja = zapis.Wersja
		if !reflect.DeepEqual(po[e.ID], chce) || !reflect.DeepEqual(*zapis.Skutki[i].Przywrocony, chce) {
			t.Errorf("wrócił %+v, w wyniku zapisu %+v, a miał być %+v", po[e.ID], *zapis.Skutki[i].Przywrocony, chce)
		}
	}
}

func TestPrzywracaTylkoOsobaKtoraUsunela(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id, inna := DodajTablice(t, m), DodajTablice(t, m)
	const ola, kuba = 1, 2
	e := duzyElement(uuid.NewV4(), 0)
	zapiszListy(t, m, listaOsoby(id, ola, Zmiana{Operacja: Dodaj, Element: e}))

	for nazwa, l := range map[string]Lista{
		"element, który jest":       listaOsoby(id, ola, operacje(Dodaj, e)...),
		"element, którego nie było": listaOsoby(id, ola, operacje(Dodaj, duzyElement(uuid.NewV4(), 0))...),
	} {
		sprawdzPominiecie(t, m, nazwa, l)
	}
	zapiszListy(t, m, listaOsoby(id, kuba, operacje(Usun, e)...))
	// Kto usunął pierwszy, ten może przywrócić, więc usunięcie drugi raz niczego nie zmienia.
	sprawdzPominiecie(t, m, "usunięty drugi raz", listaOsoby(id, ola, operacje(Usun, e)...))
	sprawdzPominiecie(t, m, "usunięty przez inną osobę", listaOsoby(id, ola, operacje(Dodaj, e)...))
	sprawdzPominiecie(t, m, "z innej tablicy", listaOsoby(inna, kuba, operacje(Dodaj, e)...))
	if jest := zawartosc(t, m, id); len(jest) != 0 {
		t.Errorf("na tablicy jest %+v, a miało nie być nic", jest)
	}

	zapiszListy(t, m, listaOsoby(id, kuba, operacje(Dodaj, e)...))
	if len(zawartosc(t, m, id)) != 1 {
		t.Error("osoba, która usunęła element, go nie przywróciła")
	}
}

func sprawdzPominiecie(t *testing.T, m *Magazyn, nazwa string, l Lista) {
	t.Helper()
	zapis, err := m.Zapisz(t.Context(), l)
	if err != nil || !reflect.DeepEqual(zapis.Skutki, []Skutek{{}}) {
		t.Errorf("%s: skutki %+v i błąd %v, a miał być jeden pusty skutek", nazwa, zapis.Skutki, err)
	}
}

func TestUsunietegoElementuNieMoznaZmienicAniDodacDrugiRaz(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	e := duzyElement(uuid.NewV4(), 0)
	zapiszListy(t, m, listaOsoby(id, 1, Zmiana{Operacja: Dodaj, Element: e}), listaOsoby(id, 1, operacje(Usun, e)...))
	for operacja, chce := range map[Operacja]error{Zmien: ErrBrakElementu, Dodaj: ErrElementIstnieje} {
		if _, err := m.Zapisz(t.Context(), listaOsoby(id, 1, Zmiana{Operacja: operacja, Element: e})); !errors.Is(err, chce) {
			t.Errorf("%s: błąd %v, a miał być %v", operacja, err, chce)
		}
	}
}

func TestDuzePrzywrocenieWracaBezWygladu(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	var elementy []Element
	for range 3 {
		e := duzyElement(uuid.NewV4(), 0)
		e.Wyglad = json.RawMessage(`"` + strings.Repeat("a", maksPrzywroconych/2) + `"`)
		elementy = append(elementy, e)
		zapiszListy(t, m, listaOsoby(id, 1, Zmiana{Operacja: Dodaj, Element: e}))
	}
	for ile, chce := range map[int]bool{1: false, 3: true} {
		zapiszListy(t, m, listaOsoby(id, 1, operacje(Usun, elementy[:ile]...)...))
		zapis, err := m.Zapisz(t.Context(), listaOsoby(id, 1, operacje(Dodaj, elementy[:ile]...)...))
		if err != nil || zapis.BezWygladu != chce {
			t.Errorf("przywrócono %d: BezWygladu %t i błąd %v, a miało być %t", ile, zapis.BezWygladu, err, chce)
		}
	}
}

func TestUsunieteElementyZnikajaPorcjamiPoSiedmiuDniach(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := otworz(t, nowyFolder(t))
		id := DodajTablice(t, m)
		e := duzyElement(uuid.NewV4(), 0)
		zapiszListy(t, m, listaOsoby(id, 1, Zmiana{Operacja: Dodaj, Element: e}), listaOsoby(id, 1, operacje(Usun, e)...))
		time.Sleep(6 * 24 * time.Hour)
		zapiszListy(t, m, listaOsoby(id, 1, operacje(Dodaj, e)...))
		if len(zawartosc(t, m, id)) != 1 {
			t.Fatal("po 6 dniach element nie wrócił")
		}

		zapiszListy(t, m, listaOsoby(id, 1, operacje(Usun, e)...))
		time.Sleep(8 * 24 * time.Hour)
		dodajDawnoUsuniete(t, m, id, 2*maksWpisow)
		for _, zostaje := range []int{maksWpisow + 1, 1, 0} {
			sprawdzPominiecie(t, m, "brak", listaOsoby(id, 1, operacje(Usun, duzyElement(uuid.NewV4(), 0))...))
			for _, tabela := range []string{"elementy", "usuniete"} {
				if ile := ileWierszy(t, m, tabela); ile != zostaje {
					t.Errorf("w tabeli %s jest %d wierszy, a miało być %d", tabela, ile, zostaje)
				}
			}
		}
		sprawdzPominiecie(t, m, "skasowany na stałe", listaOsoby(id, 1, operacje(Dodaj, e)...))
	})
}

func TestKasowanieUsunietychLiczySieDoLimituTransakcji(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	dodajDawnoUsuniete(t, m, id, maksWpisow)
	z := &zapisujacy{baza: m.zapis, kolejka: make(chan zlecenie, 3)}
	for range cap(z.kolejka) {
		z.kolejka <- zlecenie{lista: listaZKreska(id)}
	}
	for _, chce := range []int{1, 2} {
		zlecenia, _, err := z.zapiszRazem(t.Context(), <-z.kolejka)
		if err != nil || len(zlecenia) != chce {
			t.Fatalf("w transakcji jest %d list (błąd %v), a miało być %d", len(zlecenia), err, chce)
		}
	}
}

// dodajDawnoUsuniete wpisuje od razu do bazy elementy usunięte dawniej niż czasSladow.
func dodajDawnoUsuniete(t *testing.T, m *Magazyn, tablica uuid.UUID, ile int) {
	t.Helper()
	for _, polecenie := range []string{`
		WITH RECURSIVE numery (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM numery WHERE i < ?2)
		INSERT INTO elementy (tablica, id, rodzaj, x0, y0, x1, y1, autor, kolejnosc, wersja, wyglad)
		SELECT ?1, 'dawny' || i, 'kreska', 0, 0, 0, 0, 1, i, 0, '{}' FROM numery`, `
		INSERT INTO usuniete SELECT tablica, id, 1, 0 FROM elementy WHERE tablica = ?1 AND id LIKE 'dawny%' LIMIT ?2`,
	} {
		if _, err := m.zapis.ExecContext(t.Context(), polecenie, tablica, ile); err != nil {
			t.Fatal(err)
		}
	}
}

func ileWierszy(t *testing.T, m *Magazyn, tabela string) (ile int) {
	t.Helper()
	if err := m.odczyt.QueryRowContext(t.Context(), "SELECT count(*) FROM "+tabela).Scan(&ile); err != nil {
		t.Fatal(err)
	}
	return ile
}
