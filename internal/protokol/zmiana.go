// Package protokol opisuje wiadomości od przeglądarki i sprawdza je, zanim trafią dalej.
// Kształt danych i limity opisuje PROTOKOL.md.
package protokol

import (
	"encoding/json"
	"errors"
	"fmt"
	"uuid"
)

const maksRozmiar = 64 << 10 // bajtów w jednej wiadomości

// Operacja mówi, co zrobić z elementem.
type Operacja string

// Wszystkie operacje.
const (
	Dodaj Operacja = "dodaj"
	Zmien Operacja = "zmien"
	Usun  Operacja = "usun"
)

// Zmiana to jedna operacja na jednym elemencie. Przy Usun element ma tylko identyfikator.
type Zmiana struct {
	Operacja Operacja
	Element  Element
}

// ListaZmian zapisuje się w całości albo wcale. Po jej identyfikatorze serwer poznaje ponowne wysłanie.
type ListaZmian struct {
	ID     uuid.UUID
	Zmiany []Zmiana
}

// CzytajZmiane zamienia JSON od przeglądarki na sprawdzoną listę zmian. Błąd nadaje się do pokazania nadawcy.
func CzytajZmiane(dane []byte) (ListaZmian, error) {
	if len(dane) > maksRozmiar {
		return ListaZmian{}, fmt.Errorf("wiadomość jest za duża: %d bajtów, a może mieć najwyżej %d", len(dane), maksRozmiar)
	}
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
	if len(surowa.Zmiany) == 0 {
		return ListaZmian{}, errors.New("lista zmian jest pusta")
	}

	lista := ListaZmian{ID: id}
	for i, surowaZmiana := range surowa.Zmiany {
		zmiana, err := czytajJednaZmiane(surowaZmiana)
		if err != nil {
			return ListaZmian{}, fmt.Errorf("zmiana %d: %w", i+1, err)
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
	}
	if err := dekoduj(dane, &surowa); err != nil {
		return Zmiana{}, err
	}
	switch surowa.Operacja {
	case Dodaj, Zmien:
		if surowa.Element == nil {
			return Zmiana{}, errors.New("brakuje elementu")
		}
		element, err := czytajElement(surowa.Element)
		return Zmiana{Operacja: surowa.Operacja, Element: element}, err
	case Usun:
		id, err := czytajID(surowa.ID)
		return Zmiana{Operacja: Usun, Element: Element{ID: id}}, err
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
