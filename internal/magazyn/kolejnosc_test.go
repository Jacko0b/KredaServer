// Testy kolejności: co leży nad czym po przeniesieniu i cofnięciu, których elementów nie da się przenieść i limity.

package magazyn

import (
	"cmp"
	"errors"
	"maps"
	"os"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"
	"uuid"
)

// cofniecia oddają elementom kolejność sprzed podanej listy.
func cofniecia(lista Lista, elementy ...Element) []Zmiana {
	zmiany := operacje(CofnijKolejnosc, elementy...)
	for i := range zmiany {
		zmiany[i].Lista = lista.ID
	}
	return zmiany
}

// sprawdzKolejnosc porównuje elementy kawałka 0,0, od najniższego, i pilnuje, żeby żadne dwa nie miały tego samego miejsca.
func sprawdzKolejnosc(t *testing.T, m *Magazyn, tablica uuid.UUID, kiedy string, chce ...Element) {
	t.Helper()
	sa := slices.SortedFunc(maps.Values(zawartosc(t, m, tablica)), func(a, b Element) int { return cmp.Compare(a.Kolejnosc, b.Kolejnosc) })
	id := func(elementy []Element) (ids []uuid.UUID) {
		for _, e := range elementy {
			ids = append(ids, e.ID)
		}
		return ids
	}
	if !slices.Equal(id(sa), id(chce)) {
		t.Errorf("%s: od najniższego leżą %v, a miały leżeć %v", kiedy, id(sa), id(chce))
	}
	for i := range len(sa) - 1 {
		if sa[i].Kolejnosc == sa[i+1].Kolejnosc {
			t.Errorf("%s: dwa elementy mają miejsce %d", kiedy, sa[i].Kolejnosc)
		}
	}
}

func TestPrzeniesienieICofanieKilkaRazy(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	a, b, c := kreskaO(1), kreskaO(1), kreskaO(1)
	zapiszListy(t, m, listaOsoby(id, 1, dodania(a, b, c)...))

	naWierzch := listaOsoby(id, 1, operacje(NaWierzch, a, b)...)
	zapiszListy(t, m, naWierzch)
	sprawdzKolejnosc(t, m, id, "a i b na wierzch", c, a, b)
	podSpod := listaOsoby(id, 1, operacje(PodSpod, b, a)...)
	zapiszListy(t, m, podSpod)
	sprawdzKolejnosc(t, m, id, "a i b pod spód", a, b, c)

	cofniecieSpodu := listaOsoby(id, 1, cofniecia(podSpod, a, b)...)
	zapiszListy(t, m, cofniecieSpodu)
	sprawdzKolejnosc(t, m, id, "cofnięty spód", c, a, b)
	cofniecieWierzchu := listaOsoby(id, 1, cofniecia(naWierzch, b, a)...)
	zapiszListy(t, m, cofniecieWierzchu)
	sprawdzKolejnosc(t, m, id, "cofnięty wierzch", a, b, c)

	zapiszListy(t, m, listaOsoby(id, 1, cofniecia(cofniecieWierzchu, a, b)...))
	sprawdzKolejnosc(t, m, id, "ponowiony wierzch", c, a, b)
	zapiszListy(t, m, listaOsoby(id, 1, cofniecia(cofniecieSpodu, b, a)...))
	sprawdzKolejnosc(t, m, id, "ponowiony spód", a, b, c)
}

func TestNowyElementNieZajmujeDawnegoMiejsca(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	dol, gora, nowy := kreskaO(1), kreskaO(1), kreskaO(1)
	podSpod := listaOsoby(id, 1, operacje(PodSpod, gora)...)
	zapiszListy(t, m, listaOsoby(id, 1, dodania(dol, gora)...), podSpod, listaOsoby(id, 2, dodania(nowy)...))
	sprawdzKolejnosc(t, m, id, "po dodaniu", gora, dol, nowy)

	zapiszListy(t, m, listaOsoby(id, 1, cofniecia(podSpod, gora)...))

	sprawdzKolejnosc(t, m, id, "po cofnięciu", dol, gora, nowy)
}

func TestPrzeniesienieZmieniaTylkoKolejnoscITrafiaDoRoznic(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	const ola, kuba = 1, 2
	dol, gora := kreskaO(2), kreskaO(2)
	wersja := zapiszListy(t, m, listaOsoby(id, ola, dodania(dol, gora)...))
	chce := zawartosc(t, m, id)[dol.ID]

	zapis, err := m.Zapisz(t.Context(), listaOsoby(id, kuba, operacje(NaWierzch, dol)...))
	if err != nil {
		t.Fatal(err)
	}

	chce.Kolejnosc, chce.Wersja = 3, zapis.Wersja
	if skutek := zapis.Skutki[0]; skutek.Kolejnosc != 3 || !reflect.DeepEqual(*skutek.ZBazy, chce) {
		t.Errorf("skutek %+v, a miał mieć element %+v", skutek, chce)
	}
	o, err := m.CzytajKawalek(t.Context(), id, Kawalek{}, Postep{Od: wersja})
	if err != nil || o.OdNowa || len(o.Usuniete) != 0 || !reflect.DeepEqual(o.Elementy, []Element{chce}) {
		t.Errorf("różnice %+v (błąd %v), a miał w nich być tylko %+v", o, err, chce)
	}
}

func TestPrzeniesieniePomijaElementyKtorychNieMa(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id, inna := DodajTablice(t, m), DodajTablice(t, m)
	jest, usuniety, obcy, nadObcym := kreskaO(1), kreskaO(1), kreskaO(1), kreskaO(1)
	przeniesienieObcego := listaOsoby(inna, 1, operacje(NaWierzch, obcy)...)
	zapiszListy(t, m,
		listaOsoby(id, 1, dodania(jest, usuniety)...), listaOsoby(id, 1, operacje(Usun, usuniety)...),
		listaOsoby(inna, 1, dodania(obcy, nadObcym)...), przeniesienieObcego)
	przed := zawartosc(t, m, inna)

	for _, operacja := range []Operacja{NaWierzch, PodSpod} {
		lista := listaOsoby(id, 1, operacje(operacja, usuniety, obcy, jest)...)
		zapis, err := m.Zapisz(t.Context(), lista)
		if err != nil || len(zapis.Skutki) != 3 || !reflect.DeepEqual(zapis.Skutki[:2], []Skutek{{}, {}}) || zapis.Skutki[2].ZBazy == nil {
			t.Errorf("%s: skutki %+v i błąd %v, a miał się przenieść tylko ostatni", operacja, zapis.Skutki, err)
		}
		sprawdzPominiecie(t, m, "cofnięcie pominiętego", listaOsoby(id, 1, cofniecia(lista, usuniety)...))
	}
	sprawdzPominiecie(t, m, "cofnięcie listy innej tablicy", listaOsoby(id, 1, cofniecia(przeniesienieObcego, obcy)...))
	sprawdzPominiecie(t, m, "cofnięcie nieznanej listy", listaOsoby(id, 1, cofniecia(Lista{ID: uuid.NewV4()}, jest)...))
	if po := zawartosc(t, m, inna); !reflect.DeepEqual(po, przed) {
		t.Errorf("elementy innej tablicy zmieniły się z %+v na %+v", przed, po)
	}
}

func TestZaDuzePrzeniesienieNiczegoNieZmienia(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	var ciezkie []Element
	for range 11 { // po około 50 KB, więc dziesięć to jeszcze nie jest za dużo
		ciezkie = append(ciezkie, kreskaO(4600))
	}
	zapiszListy(t, m, listaOsoby(id, 1, dodania(ciezkie...)...), listaOsoby(id, 1, operacje(PodSpod, ciezkie[:10]...)...))
	przed := zawartosc(t, m, id)

	if _, err := m.Zapisz(t.Context(), listaOsoby(id, 1, operacje(NaWierzch, ciezkie...)...)); !errors.Is(err, ErrZaDuzaLista) {
		t.Errorf("błąd %v, a miał być ErrZaDuzaLista", err)
	}
	if po := zawartosc(t, m, id); !reflect.DeepEqual(po, przed) {
		t.Error("odrzucona lista zmieniła elementy")
	}
	if ile := ileWierszy(t, m, "dawne_kolejnosci"); ile != 10 {
		t.Errorf("zapamiętanych miejsc jest %d, a miało być 10 z przyjętej listy", ile)
	}
}

func TestDawneKolejnosciZnikajaPorcjamiPoSiedmiuDniach(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := otworz(t, nowyFolder(t))
		id := DodajTablice(t, m)
		a, b := kreskaO(1), kreskaO(1)
		naWierzch := listaOsoby(id, 1, operacje(NaWierzch, a)...)
		zapiszListy(t, m, listaOsoby(id, 1, dodania(a, b)...), naWierzch)
		time.Sleep(6 * 24 * time.Hour)
		cofniecie := listaOsoby(id, 1, cofniecia(naWierzch, a)...)
		zapiszListy(t, m, cofniecie)
		sprawdzKolejnosc(t, m, id, "cofnięte po 6 dniach", a, b)

		time.Sleep(8 * 24 * time.Hour)
		dodajStareKolejnosci(t, m, id, 2*maksWpisow-2) // dwie są już z list wyżej
		for _, zostaje := range []int{maksWpisow, 0} {
			sprawdzPominiecie(t, m, "brak", listaOsoby(id, 1, operacje(Usun, kreskaO(1))...))
			if ile := ileWierszy(t, m, "dawne_kolejnosci"); ile != zostaje {
				t.Errorf("zostało %d dawnych miejsc, a miało być %d", ile, zostaje)
			}
		}
		sprawdzPominiecie(t, m, "za stare", listaOsoby(id, 1, cofniecia(cofniecie, a)...))
	})
}

func TestKasowanieDawnychKolejnosciLiczySieDoLimituTransakcji(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	dodajStareKolejnosci(t, m, id, maksWpisow)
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

// dodajStareKolejnosci wpisuje od razu do bazy miejsca zapamiętane dawniej niż czasSladow.
func dodajStareKolejnosci(t *testing.T, m *Magazyn, tablica uuid.UUID, ile int) {
	t.Helper()
	_, err := m.zapis.ExecContext(t.Context(), `
		WITH RECURSIVE numery (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM numery WHERE i < ?)
		INSERT INTO dawne_kolejnosci SELECT ?, 'dawna', i, i, 0 FROM numery`, ile, tablica)
	if err != nil {
		t.Fatal(err)
	}
}

func TestPoMigracjiNoweMiejsceJestNadDawnymi(t *testing.T) {
	folder := nowyFolder(t)
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	bazaSprzedOdwiedzin(t, folder) // tablica „a” ma jeden element, na miejscu 1
	m := otworz(t, folder)

	var kolejnosc int64
	if err := m.zapis.QueryRowContext(t.Context(), nadWszystkimi, "a").Scan(&kolejnosc); err != nil || kolejnosc != 2 {
		t.Errorf("następne miejsce to %d (błąd %v), a miało być 2", kolejnosc, err)
	}
}
