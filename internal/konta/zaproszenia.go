// Zaproszenia: właściciel tablicy tworzy link z losowym kluczem, a kto go zna, może dołączyć, dopóki są miejsca.

package konta

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/magazyn"
)

const (
	najwiecejMiejsc    = 10
	waznoscZaproszenia = 24 * time.Hour
)

var (
	// ErrZaproszenie nie mówi, czy zaproszenie jest zużyte, wygasłe, cofnięte czy zmyślone.
	ErrZaproszenie = errors.New("zaproszenie nie działa")
	// ErrLiczbaMiejsc znaczy, że zaproszenie ma być dla zbyt wielu osób albo dla nikogo.
	ErrLiczbaMiejsc = errors.New("zaproszenie może być dla 1 do 10 osób")
)

// Zapros tworzy zaproszenie dla podanej liczby osób i zwraca jego identyfikator oraz klucz do linku, którego nie da się
// później odczytać.
func (k *Konta) Zapros(ctx context.Context, p Przepustka, miejsca int) (id int64, klucz string, err error) {
	if err := p.wymagajWlasciciela(); err != nil {
		return 0, "", err
	}
	if miejsca < 1 || miejsca > najwiecejMiejsc {
		return 0, "", ErrLiczbaMiejsc
	}
	klucz = nowyKlucz()
	teraz := time.Now()
	id, err = k.magazyn.DodajZaproszenie(ctx, p.tablica, skrotKlucza(klucz), miejsca, teraz, teraz.Add(waznoscZaproszenia))
	return id, klucz, err
}

// Zaproszenia zwraca czynne zaproszenia na tablicę, od najnowszego.
func (k *Konta) Zaproszenia(ctx context.Context, p Przepustka) ([]magazyn.Zaproszenie, error) {
	if err := p.wymagajWlasciciela(); err != nil {
		return nil, err
	}
	return k.magazyn.CzynneZaproszenia(ctx, p.tablica, time.Now())
}

// CofnijZaproszenie sprawia, że link przestaje działać. Powtórzone nic nie zmienia.
func (k *Konta) CofnijZaproszenie(ctx context.Context, p Przepustka, id int64) error {
	if err := p.wymagajWlasciciela(); err != nil {
		return err
	}
	return k.magazyn.UsunZaproszenie(ctx, p.tablica, id)
}

// Dolacz wpuszcza osobę, która ma już konto, i zwraca identyfikator tablicy.
func (k *Konta) Dolacz(ctx context.Context, osoba Osoba, zaproszenie string) (uuid.UUID, error) {
	tablica, err := k.magazyn.Dolacz(ctx, skrotKlucza(zaproszenie), osoba.id, time.Now())
	return tablica, bladZaproszenia(err)
}

func (k *Konta) sprawdzZaproszenie(ctx context.Context, skrot []byte) error {
	return bladZaproszenia(k.magazyn.SprawdzZaproszenie(ctx, skrot, time.Now()))
}

func bladZaproszenia(err error) error {
	if errors.Is(err, magazyn.ErrBrak) {
		return ErrZaproszenie
	}
	return err
}
