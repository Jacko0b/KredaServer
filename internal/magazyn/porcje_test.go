// Testy odczytu dużego kawałka porcjami, także wtedy, gdy między nimi tablica się zmienia albo mija wiele dni.
package magazyn_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

const cwiercPorcji = 128 << 10 // bajtów wyglądu

func ciezki() magazyn.Element {
	e := element(100, 100, 200, 200)
	e.Wyglad = json.RawMessage(`"` + strings.Repeat("a", cwiercPorcji) + `"`)
	return e
}

// zapiszCiezkie dodaje elementy, każdy osobną listą, i zwraca je w kolejności odczytu.
func (b tablica) zapiszCiezkie(ile int) (elementy []magazyn.Element) {
	b.t.Helper()
	for range ile {
		e := ciezki()
		b.zapisz(dodanie(e))
		elementy = append(elementy, e)
	}
	slices.SortFunc(elementy, func(x, y magazyn.Element) int { return strings.Compare(x.ID.String(), y.ID.String()) })
	return elementy
}

// porcja sprawdza też, że odczyt skończył się na elemencie, który wypełnił porcję.
func (b tablica) porcja(p magazyn.Postep) magazyn.Odczyt {
	b.t.Helper()
	o, err := b.m.CzytajKawalek(b.t.Context(), b.id, magazyn.Kawalek{}, p)
	if err != nil {
		b.t.Fatal(err)
	}
	przedOstatnim := 0
	for _, e := range o.Elementy[:max(len(o.Elementy)-1, 0)] {
		przedOstatnim += len(e.Wyglad)
	}
	if przedOstatnim >= 4*cwiercPorcji {
		b.t.Fatalf("porcja miała już %d B, a doszedł do niej następny element", przedOstatnim)
	}
	return o
}

// doKonca dogrywa do kopii porcję i wszystkie następne.
func (b tablica) doKonca(k *kopia, o magazyn.Odczyt) {
	b.t.Helper()
	for k.dograj(o); o.Dalej; k.dograj(o) {
		o = b.porcja(o.Postep)
	}
}

func (k *kopia) identyfikatory() []uuid.UUID {
	return slices.Collect(maps.Keys(k.elementy))
}

// Zmiany zapisane między porcjami czytający dostaje osobno. Test sprawdza, że różnice od wersji odczytu zawierają je
// wszystkie, także te, które dotyczą elementów z porcji już przeczytanych.
func TestZmianyMiedzyPorcjamiNieGina(t *testing.T) {
	b := nowaTablica(t)
	e := b.zapiszCiezkie(12)
	poczatek := b.zapisz(dodanie(element(5*bok, 0, 5*bok+1, 1)))

	var k kopia
	pierwsza := b.porcja(magazyn.Postep{})
	if !pierwsza.OdNowa || !pierwsza.Dalej {
		t.Fatalf("pierwsza porcja: OdNowa=%t, Dalej=%t", pierwsza.OdNowa, pierwsza.Dalej)
	}
	przeczytany, nieprzeczytany, dodany := e[0], e[11], element(100, 100, 200, 200)
	b.zapisz(usuniecie(przeczytany.ID), usuniecie(nieprzeczytany.ID), dodanie(dodany))
	b.doKonca(&k, pierwsza)
	if k.wersja != poczatek {
		t.Errorf("odczyt ma wersję %d, a miał mieć wersję z chwili pierwszej porcji: %d", k.wersja, poczatek)
	}
	b.doKonca(&k, b.porcja(magazyn.Postep{Od: k.wersja}))
	sprawdzZbior(t, "kawałek po różnicach", k.identyfikatory(), append(identyfikatory(e[1:11]), dodany.ID))
}

func TestRozniceTezPrzychodzaPorcjami(t *testing.T) {
	b := nowaTablica(t)
	usuwany := element(100, 100, 200, 200)
	od := b.zapisz(dodanie(usuwany))
	k := kopia{elementy: map[uuid.UUID]magazyn.Element{usuwany.ID: usuwany}}
	e := b.zapiszCiezkie(9)
	b.zapisz(usuniecie(usuwany.ID))

	o := b.porcja(magazyn.Postep{Od: od})
	if o.OdNowa || !o.Dalej {
		t.Fatalf("pierwsza porcja różnic: OdNowa=%t, Dalej=%t", o.OdNowa, o.Dalej)
	}
	b.doKonca(&k, o)
	sprawdzZbior(t, "kawałek po różnicach", k.identyfikatory(), identyfikatory(e))
}

func TestSladySkasowaneMiedzyPorcjamiKazaCzytacOdNowa(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := nowaTablica(t)
		usuwany := element(100, 100, 200, 200)
		od := b.zapisz(dodanie(usuwany))
		k := kopia{elementy: map[uuid.UUID]magazyn.Element{usuwany.ID: usuwany}}
		e := b.zapiszCiezkie(9)
		b.zapisz(usuniecie(usuwany.ID))

		roznice, calosc := b.porcja(magazyn.Postep{Od: od}), b.porcja(magazyn.Postep{})
		time.Sleep(8 * doba)
		b.zapisz(dodanie(element(5*bok, 0, 5*bok+1, 1))) // przy okazji kasuje ślad
		k.dograj(roznice)
		druga := b.porcja(roznice.Postep)
		if !druga.OdNowa {
			t.Error("różnice bez skasowanego śladu przyszły jako pełne")
		}
		b.doKonca(&k, druga)
		sprawdzZbior(t, "kawałek wczytany od nowa", k.identyfikatory(), identyfikatory(e))
		if b.porcja(calosc.Postep).OdNowa {
			t.Error("czytanie całego kawałka zaczęło się drugi raz, choć nie potrzebuje śladów")
		}
	})
}
