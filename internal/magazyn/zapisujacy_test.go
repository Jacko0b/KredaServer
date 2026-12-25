// Testy zapisującego: zamykanie magazynu i odrzucanie tego, czego nie da się zapisać.

package magazyn

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"uuid"
)

func listaZKreska(tablica uuid.UUID) Lista {
	kreska := Element{ID: uuid.NewV4(), Rodzaj: "kreska", Wyglad: json.RawMessage(`{}`)}
	return Lista{ID: uuid.NewV4(), Tablica: tablica, Zmiany: []Zmiana{{Operacja: Dodaj, Element: kreska}}}
}

func TestZamknietyMagazynMaWszystkiePrzyjeteListy(t *testing.T) {
	folder := nowyFolder(t)
	m := otworz(t, folder)
	id := DodajTablice(t, m)

	var grupa sync.WaitGroup
	var blokada sync.Mutex
	przyjete := 0
	for range 50 {
		grupa.Go(func() {
			_, err := m.Zapisz(t.Context(), listaZKreska(id))
			if err != nil {
				if !errors.Is(err, ErrZamkniety) {
					t.Error(err)
				}
				return
			}
			blokada.Lock()
			defer blokada.Unlock()
			przyjete++
		})
	}
	if err := m.Zamknij(); err != nil {
		t.Fatal(err)
	}
	grupa.Wait()
	if _, err := m.Zapisz(t.Context(), listaZKreska(id)); !errors.Is(err, ErrZamkniety) {
		t.Errorf("zapis po zamknięciu: błąd %v, a miał być ErrZamkniety", err)
	}

	o, err := otworz(t, folder).CzytajKawalek(t.Context(), id, Kawalek{}, Postep{Od: 0})
	if err != nil || len(o.Elementy) != przyjete {
		t.Errorf("w bazie jest %d kresek (błąd %v), a potwierdzonych było %d", len(o.Elementy), err, przyjete)
	}
}

func TestOdrzuconeListy(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	pierwsza := listaZKreska(id)
	if _, err := m.Zapisz(t.Context(), pierwsza); err != nil {
		t.Fatal(err)
	}

	ponowneDodanie := pierwsza
	ponowneDodanie.ID = uuid.NewV4()
	if _, err := m.Zapisz(t.Context(), ponowneDodanie); !errors.Is(err, ErrElementIstnieje) {
		t.Errorf("drugie dodanie elementu w nowej liście: błąd %v, a miał być ErrElementIstnieje", err)
	}
	if _, err := m.Zapisz(t.Context(), listaZKreska(uuid.NewV4())); err == nil {
		t.Error("lista dla nieistniejącej tablicy została przyjęta")
	}
	przerwany, przerwij := context.WithCancel(t.Context())
	przerwij()
	if _, err := m.Zapisz(przerwany, listaZKreska(id)); !errors.Is(err, context.Canceled) {
		t.Errorf("zapis z przerwanym kontekstem: błąd %v", err)
	}
}

func TestWersjaZPrzyszlosciCzytaKawalekOdNowa(t *testing.T) {
	m := otworz(t, nowyFolder(t))
	id := DodajTablice(t, m)
	zapis, err := m.Zapisz(t.Context(), listaZKreska(id))
	if err != nil {
		t.Fatal(err)
	}
	o, err := m.CzytajKawalek(t.Context(), id, Kawalek{}, Postep{Od: zapis.Wersja + 1})
	if err != nil || !o.OdNowa || len(o.Elementy) != 1 {
		t.Errorf("odczyt %+v i błąd %v, a miał być cały kawałek", o, err)
	}
}
