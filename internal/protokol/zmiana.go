// Lista zmian: co dodać, zmienić i usunąć na tablicy.

package protokol

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"uuid"
)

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

// Zmiana to jedna operacja na jednym elemencie. Cały element mają tylko Zmien i Dodaj, a przy pozostałych i przy Dodaj,
// które przywraca usunięty, ma on sam identyfikator.
type Zmiana struct {
	Operacja Operacja
	Element  Element
	Miejsce  Punkt     // tylko przy Przesun: nowe miejsce punktu początkowego elementu
	Lista    uuid.UUID // tylko przy CofnijKolejnosc: lista, sprzed której element odzyskuje kolejność
}

// Punkt to miejsce na tablicy.
type Punkt struct{ X, Y int64 }

// ListaZmian zapisuje się w całości albo wcale. Po jej identyfikatorze serwer poznaje ponowne wysłanie.
type ListaZmian struct {
	ID     uuid.UUID
	Zmiany []Zmiana
}

// CzytaWyglad mówi, czy zapis listy może czytać z bazy elementy, których wyglądu w niej nie ma: podane samym identyfikatorem
// albo strzałki przypięte do zmienionych. Krótka lista może wtedy oznaczać dużo danych.
func (l ListaZmian) CzytaWyglad() bool {
	return slices.ContainsFunc(l.Zmiany, func(z Zmiana) bool {
		return z.Operacja != Dodaj || z.Element.Rodzaj == ""
	})
}

// czytajZmiane razem z błędem zwraca listę z samym identyfikatorem, jeśli udało się go odczytać.
func czytajZmiane(dane []byte) (ListaZmian, error) {
	var surowa struct {
		ID     string            `json:"id"`
		Zmiany []json.RawMessage `json:"zmiany"`
	}
	if err := dekoduj(dane, &surowa); err != nil {
		return ListaZmian{}, err
	}
	id, err := czytajID(surowa.ID)
	if err != nil {
		return ListaZmian{}, fmt.Errorf("lista zmian: %w", err)
	}
	lista := ListaZmian{ID: id}
	if len(surowa.Zmiany) == 0 {
		return lista, errors.New("lista zmian jest pusta")
	}
	for i, surowaZmiana := range surowa.Zmiany {
		zmiana, err := czytajJednaZmiane(surowaZmiana)
		if err != nil {
			return ListaZmian{ID: id}, fmt.Errorf("zmiana %d: %w", i+1, err)
		}
		lista.Zmiany = append(lista.Zmiany, zmiana)
	}
	return lista, nil
}

func czytajJednaZmiane(dane []byte) (Zmiana, error) {
	var surowa struct {
		Operacja Operacja        `json:"operacja"`
		ID       string          `json:"id"`
		Element  json.RawMessage `json:"element"`
		X        *int64          `json:"x"`
		Y        *int64          `json:"y"`
		Lista    string          `json:"lista"`
	}
	if err := dekoduj(dane, &surowa); err != nil {
		return Zmiana{}, err
	}
	przywraca := surowa.Operacja == Dodaj && surowa.Element == nil
	switch {
	case surowa.Operacja == Usun, surowa.Operacja == NaWierzch, surowa.Operacja == PodSpod, przywraca:
		id, err := czytajID(surowa.ID)
		return Zmiana{Operacja: surowa.Operacja, Element: Element{ID: id}}, err
	case surowa.Operacja == Przesun:
		id, err := czytajID(surowa.ID)
		if err != nil {
			return Zmiana{}, err
		}
		miejsce, err := czytajPunkt(surowa.X, surowa.Y)
		return Zmiana{Operacja: Przesun, Element: Element{ID: id}, Miejsce: miejsce}, err
	case surowa.Operacja == CofnijKolejnosc:
		id, err := czytajID(surowa.ID)
		if err != nil {
			return Zmiana{}, err
		}
		lista, err := czytajID(surowa.Lista)
		if err != nil {
			return Zmiana{}, fmt.Errorf("cofana lista: %w", err)
		}
		return Zmiana{Operacja: CofnijKolejnosc, Element: Element{ID: id}, Lista: lista}, nil
	case surowa.Operacja == Dodaj, surowa.Operacja == Zmien:
		if surowa.Element == nil {
			return Zmiana{}, errors.New("brakuje elementu")
		}
		element, err := czytajElement(surowa.Element)
		return Zmiana{Operacja: surowa.Operacja, Element: element}, err
	default:
		return Zmiana{}, errors.New("nieznana operacja")
	}
}

func czytajID(tekst string) (uuid.UUID, error) {
	if tekst == "" {
		return uuid.UUID{}, errors.New("brakuje identyfikatora")
	}
	id, err := uuid.Parse(tekst)
	if err != nil {
		return uuid.UUID{}, errors.New("identyfikator nie jest poprawnym UUID-em")
	}
	return id, nil
}

// dekoduj zastępuje komunikaty biblioteki JSON zdaniami, które można pokazać nadawcy.
func dekoduj(dane []byte, cel any) error {
	err := json.Unmarshal(dane, cel)
	if err == nil {
		return nil
	}
	if zlyTyp, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
		if zlyTyp.Field == "" {
			return errors.New("to nie jest obiekt JSON")
		}
		return fmt.Errorf("pole %q ma zły typ albo nie jest liczbą całkowitą", zlyTyp.Field)
	}
	return errors.New("to nie jest poprawny JSON")
}
