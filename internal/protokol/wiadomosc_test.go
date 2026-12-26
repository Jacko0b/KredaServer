// Testy pozostałych wiadomości: co jest przyjmowane, a co odrzucane, i jak wygląda element wysłany do przeglądarki.
package protokol_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"uuid"

	"github.com/KredaWhiteboard/KredaServer/internal/protokol"
)

func TestPoprawneWiadomosci(t *testing.T) {
	for dane, chce := range map[string]any{
		`{"typ":"kursor","x":-5,"y":7}`:                                                protokol.Kursor{X: -5, Y: 7},
		`{"typ":"widok","x":1,"y":2,"szerokosc":300,"wysokosc":200}`:                   protokol.Widok{X: 1, Y: 2, Szerokosc: 300, Wysokosc: 200},
		`{"typ":"widok","x":1,"y":2,"szerokosc":300,"wysokosc":200,"temu":2592000000}`: protokol.Widok{X: 1, Y: 2, Szerokosc: 300, Wysokosc: 200, Temu: 2_592_000_000},
		`{"typ":"widok","x":1,"y":2,"szerokosc":300,"wysokosc":200,"za":7}`:            protokol.Widok{X: 1, Y: 2, Szerokosc: 300, Wysokosc: 200, Za: 7},
		`{"typ":"widok","x":1,"y":2,"szerokosc":300,"wysokosc":200,"przyblizenie":4}`:  protokol.Widok{X: 1, Y: 2, Szerokosc: 300, Wysokosc: 200, Przyblizenie: 4},
		`{"typ":"kawalki","kawalki":[{"x":-1,"y":2,"wersja":3}]}`:                      protokol.Kawalki{Kawalki: []protokol.Kawalek{{X: -1, Y: 2, Wersja: 3}}},
		`{"typ":"kawalki","kawalki":[]}`:                                               protokol.Kawalki{Kawalki: []protokol.Kawalek{}},
		`{"typ":"porzuc","id":` + id + `}`:                                             protokol.Porzuc{ID: uuid.MustParse(strings.Trim(id, `"`))},
	} {
		if jest, err := protokol.Czytaj([]byte(dane)); err != nil || fmt.Sprint(jest) != fmt.Sprint(chce) {
			t.Errorf("%s: %+v i błąd %v, a miało być %+v", dane, jest, err, chce)
		}
	}
	if _, err := protokol.Czytaj([]byte(kawalki(200))); err != nil {
		t.Errorf("200 kawałków: %v", err)
	}
	punkty := strings.Replace(kreska, `"rodzaj":"kreska"`, `"typ":"punkty"`, 1)
	if _, err := protokol.Czytaj([]byte(punkty)); err != nil {
		t.Errorf("punkty: %v", err)
	}
}

// kawalki prosi o tyle różnych kawałków.
func kawalki(ile int) string {
	lista := make([]string, ile)
	for x := range lista {
		lista[x] = fmt.Sprintf(`{"x":%d,"y":0,"wersja":0}`, x)
	}
	return `{"typ":"kawalki","kawalki":[` + strings.Join(lista, ",") + `]}`
}

func TestOdrzuconeWiadomosci(t *testing.T) {
	for nazwa, dane := range map[string]string{
		"bez typu":             `{}`,
		"nieznany typ":         `{"typ":"nieznany"}`,
		"kursor za daleko":     `{"typ":"kursor","x":1000000000000,"y":0}`,
		"kursor nie z liczb":   `{"typ":"kursor","x":"1","y":0}`,
		"widok bez rozmiaru":   `{"typ":"widok","x":1,"y":2}`,
		"za wielki widok":      `{"typ":"widok","x":1,"y":2,"szerokosc":300,"wysokosc":2000000}`,
		"widok z przyszłości":  `{"typ":"widok","x":1,"y":2,"szerokosc":300,"wysokosc":200,"temu":-1}`,
		"zbyt dawny widok":     `{"typ":"widok","x":1,"y":2,"szerokosc":300,"wysokosc":200,"temu":2592000001}`,
		"za ujemnym kontem":    `{"typ":"widok","x":1,"y":2,"szerokosc":300,"wysokosc":200,"za":-1}`,
		"za małe przybliżenie": `{"typ":"widok","x":1,"y":2,"szerokosc":300,"wysokosc":200,"przyblizenie":0.4}`,
		"za duże przybliżenie": `{"typ":"widok","x":1,"y":2,"szerokosc":300,"wysokosc":200,"przyblizenie":4.1}`,
		"ujemna wersja":        `{"typ":"kawalki","kawalki":[{"x":0,"y":0,"wersja":-1}]}`,
		"kawałek za daleko":    `{"typ":"kawalki","kawalki":[{"x":0,"y":-1000000000000,"wersja":0}]}`,
		"za dużo kawałków":     kawalki(201),
		"powtórzony kawałek":   `{"typ":"kawalki","kawalki":[{"x":1,"y":2,"wersja":0},{"x":1,"y":2,"wersja":3}]}`,
		"punkty bez kreski":    `{"typ":"punkty","id":` + id + `}`,
		"punkty bez id":        `{"typ":"punkty"}`,
		"porzuc bez id":        `{"typ":"porzuc"}`,
		"laser bez punktu":     `{"typ":"laser","przesuniecia":[]}`,
		"laser bez listy":      `{"typ":"laser","x":0,"y":0}`,
		"laser za daleko":      `{"typ":"laser","x":1000000000,"y":0,"przesuniecia":[[1,0]]}`,
		"porzuc ze złym id":    `{"typ":"porzuc","id":"kreska"}`,
		"za duża wiadomość":    `{"typ":"kursor","x":0,"y":0,"smiec":"` + strings.Repeat("a", protokol.MaksRozmiar) + `"}`,
		"pusta lista zmian":    `{"typ":"zmiana","id":` + id + `,"zmiany":[]}`,
		"zmiana bez elementu":  string(lista(`{"operacja":"dodaj"}`)),
	} {
		t.Run(nazwa, func(t *testing.T) { odrzucona(t, []byte(dane)) })
	}
}

func TestBladListyZmianMaJejIdentyfikator(t *testing.T) {
	wiadomosc, err := protokol.Czytaj(lista(`{"operacja":"wymaz"}`))
	if odczytana, ok := wiadomosc.(protokol.ListaZmian); err == nil || !ok || `"`+odczytana.ID.String()+`"` != id {
		t.Errorf("odczyt %+v i błąd %v, a miała być lista z identyfikatorem %s", wiadomosc, err, id)
	}
}

func TestWyslanyElementMaPolaWygladuObokPozostalych(t *testing.T) {
	element := &protokol.WyslanyElement{ID: uuid.MustParse(strings.Trim(id, `"`)), Rodzaj: "kreska", Kolejnosc: 5, Wersja: 7,
		Wyglad: []byte(`{"x":1,"kolor":"#f76c00"}`)}
	dane, err := protokol.KodujZmiane(7, []protokol.WyslanaZmiana{{Operacja: protokol.Dodaj, Element: element}})
	const chce = `{"typ":"zmiana","wersja":7,"zmiany":[{"operacja":"dodaj","element":{"id":` + id +
		`,"rodzaj":"kreska","kolejnosc":5,"wersja":7,"x":1,"kolor":"#f76c00"}}]}`
	if err != nil || !json.Valid(dane) || string(dane) != chce {
		t.Errorf("błąd %v i\n%s\na miało być\n%s", err, dane, chce)
	}
}
