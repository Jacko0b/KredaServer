// Package protokol opisuje wiadomości między przeglądarką a serwerem. Te od przeglądarki sprawdza, zanim trafią dalej.
// Kształt danych i limity opisuje PROTOKOL.md.
package protokol

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"uuid"
)

const (
	// MaksRozmiar to najwięcej bajtów w jednej wiadomości od przeglądarki.
	MaksRozmiar = 64 << 10

	maksKawalkow = 200                      // tyle kawałków trzyma najwyżej przeglądarka
	maksBok      = 1_000_000                // szerokość i wysokość widoku w dziesiątych częściach jednostki
	maksTemu     = 30 * 24 * 60 * 60 * 1000 // 30 dni w milisekundach

	// Przeglądarka przybliża od 50% do 400%.
	minPrzyblizenie  = 0.5
	maksPrzyblizenie = 4
)

// Kawalki to wszystko, co karta przeglądarki teraz widzi.
type Kawalki struct {
	Kawalki []Kawalek `json:"kawalki"`
}

// Kawalek to numer kawałka i ostatnia wersja, którą zna karta. Zero znaczy, że nie zna żadnej.
type Kawalek struct {
	X      int64 `json:"x"`
	Y      int64 `json:"y"`
	Wersja int64 `json:"wersja"`
}

// Punkty to część kreski, która jest właśnie rysowana.
type Punkty struct {
	Element
}

// Porzuc mówi, że autor zrezygnował z kreski, której części wysłał w Punkty.
type Porzuc struct {
	ID uuid.UUID
}

// Laser to część śladu, który komuś właśnie świeci. Tresc ma jej punkty, a Obrys to prostokąt wokół nich.
type Laser struct {
	Obrys Obrys
	Tresc json.RawMessage
}

// Kursor to miejsce, które ktoś wskazuje.
type Kursor struct {
	X int64 `json:"x"`
	Y int64 `json:"y"`
}

// Widok to fragment tablicy widoczny na czyimś ekranie. Temu mówi, ile milisekund wcześniej osoba ostatnio coś zrobiła
// w tej karcie: po tym inni wybierają jedną z jej kart. Za to numer konta osoby, za której widokiem ta karta podąża.
// Przyblizenie (1 to 100%) przydaje się tylko do powrotu na tablicę, więc widok bez niego nie jest zapamiętywany.
type Widok struct {
	X         int64 `json:"x"`
	Y         int64 `json:"y"`
	Szerokosc int64 `json:"szerokosc"`
	Wysokosc  int64 `json:"wysokosc"`
	Temu      int64 `json:"temu"`
	Za        int64 `json:"za,omitzero"` // 0 znaczy, że za nikim

	Przyblizenie float64 `json:"przyblizenie,omitzero"`
}

// Srodek zwraca punkt tablicy na środku ekranu.
func (w Widok) Srodek() (x, y int64) {
	return w.X + w.Szerokosc/2, w.Y + w.Wysokosc/2
}

// Czytaj zamienia JSON od przeglądarki na sprawdzoną wiadomość: Kawalki, Punkty, Porzuc, Laser, Kursor,
// Widok albo ListaZmian. Błąd nadaje się do pokazania nadawcy. Razem z błędem listy zmian wraca ListaZmian z odczytanym identyfikatorem.
func Czytaj(dane []byte) (any, error) {
	if len(dane) > MaksRozmiar {
		return nil, fmt.Errorf("wiadomość jest za duża: %d bajtów, a może mieć najwyżej %d", len(dane), MaksRozmiar)
	}
	var koperta struct {
		Typ string `json:"typ"`
	}
	if err := dekoduj(dane, &koperta); err != nil {
		return nil, err
	}
	switch koperta.Typ {
	case "zmiana":
		return czytajZmiane(dane)
	case "punkty":
		return czytajPunkty(dane)
	case "porzuc":
		id, err := czytajIDKreski(dane)
		return Porzuc{ID: id}, err
	case "laser":
		return czytajLaser(dane)
	case "kawalki":
		return czytajSprawdzone[Kawalki](dane)
	case "kursor":
		return czytajSprawdzone[Kursor](dane)
	case "widok":
		return czytajSprawdzone[Widok](dane)
	default:
		return nil, errors.New("nieznany typ wiadomości")
	}
}

func czytajSprawdzone[T interface{ sprawdz() error }](dane []byte) (T, error) {
	var wiadomosc T
	if err := dekoduj(dane, &wiadomosc); err != nil {
		return wiadomosc, err
	}
	return wiadomosc, wiadomosc.sprawdz()
}

// czytajIDKreski odczytuje identyfikator kreski, która jest jeszcze rysowana.
func czytajIDKreski(dane []byte) (uuid.UUID, error) {
	var wspolne struct {
		ID string `json:"id"`
	}
	if err := dekoduj(dane, &wspolne); err != nil {
		return uuid.UUID{}, err
	}
	return czytajID(wspolne.ID)
}

func czytajPunkty(dane []byte) (Punkty, error) {
	id, err := czytajIDKreski(dane)
	if err != nil {
		return Punkty{}, err
	}
	obrys, wyglad, err := czytajKreske(dane)
	return Punkty{Element{ID: id, Obrys: obrys, Wyglad: wyglad}}, err
}

func (k Kawalki) sprawdz() error {
	if len(k.Kawalki) > maksKawalkow {
		return fmt.Errorf("prośba dotyczy %d kawałków, a może najwyżej %d", len(k.Kawalki), maksKawalkow)
	}
	type numer struct{ x, y int64 }
	byly := map[numer]bool{}
	for i, kawalek := range k.Kawalki {
		if err := sprawdzPunkt(kawalek.X, kawalek.Y); err != nil {
			return fmt.Errorf("kawałek %d: %w", i+1, err)
		}
		if kawalek.Wersja < 0 {
			return fmt.Errorf("kawałek %d: wersja nie może być ujemna", i+1)
		}
		n := numer{kawalek.X, kawalek.Y}
		if byly[n] {
			return fmt.Errorf("kawałek %d: powtarza się w prośbie", i+1)
		}
		byly[n] = true
	}
	return nil
}

func (k Kursor) sprawdz() error {
	return sprawdzPunkt(k.X, k.Y)
}

func (w Widok) sprawdz() error {
	if err := sprawdzPunkt(w.X, w.Y); err != nil {
		return err
	}
	if err := wZakresie("szerokość", w.Szerokosc, 1, maksBok); err != nil {
		return err
	}
	if err := wZakresie("wysokość", w.Wysokosc, 1, maksBok); err != nil {
		return err
	}
	if err := wZakresie("temu", w.Temu, 0, maksTemu); err != nil {
		return err
	}
	if w.Przyblizenie != 0 && (w.Przyblizenie < minPrzyblizenie || w.Przyblizenie > maksPrzyblizenie) {
		return fmt.Errorf("przybliżenie musi być od %v do %v", minPrzyblizenie, maksPrzyblizenie)
	}
	return wZakresie("za", w.Za, 0, math.MaxInt64)
}
